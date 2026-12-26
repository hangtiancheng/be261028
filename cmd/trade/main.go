// Command trade serves order locking, settlement and refunds over RPC.
// Refunds restore capacity in MySQL before publishing the corresponding event.
package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/bootstrap"
	"github.com/hangtiancheng/be261028/internal/config"
	"github.com/hangtiancheng/be261028/internal/dao"
	"github.com/hangtiancheng/be261028/internal/infra/db"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	"github.com/hangtiancheng/be261028/internal/infra/kafkax"
	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/rpc"
	"github.com/hangtiancheng/be261028/internal/trade"
	yukino_rpc "github.com/hangtiancheng/yukino.go/libs/yukino_rpc/pkg/rpc"
)

func main() {
	cfg, err := bootstrap.LoadConfig(bootstrap.ConfigPath("configs/trade.yaml"), "trade")
	if err != nil {
		log.Fatalf("[trade] failed to load config: %v", err)
	}
	log.Printf("[trade] starting service name:%s rpc:%s metrics:%s", cfg.Service.Name, cfg.Service.RPCAddr, cfg.Service.MetricsAddr)

	ctx := bootstrap.SignalContext()

	// MySQL
	gdb, err := db.New(cfg.MySQL)
	if err != nil {
		log.Fatalf("[trade] failed to connect to MySQL: %v", err)
	}
	defer db.Close(gdb) //nolint:errcheck

	// Redis
	redis, err := redisx.New(cfg.Redis)
	if err != nil {
		log.Fatalf("[trade] failed to connect to Redis: %v", err)
	}
	defer redis.Close()

	// Kafka topics (the broker has auto-create disabled, so create them explicitly at startup).
	if err := kafkax.EnsureTopics(cfg.Kafka.Brokers, cfg.Kafka.ClientID,
		[]string{cfg.Kafka.TopicTeamSuccess, cfg.Kafka.TopicTeamRefund}); err != nil {
		log.Fatalf("[trade] failed to create Kafka topics: %v", err)
	}

	// Kafka producer
	producer, err := kafkax.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.ClientID)
	if err != nil {
		log.Fatalf("[trade] failed to create the Kafka producer: %v", err)
	}
	defer producer.Close()

	// DCC (subscribe to dynamic config).
	dccService := dcc.New(cfg.DCC.Topic, cfg.DCC.Defaults)
	if err := dccService.Refresh(ctx, redis); err != nil {
		log.Fatalf("load dynamic configuration: %v", err)
	}
	go dccService.Subscribe(ctx, redis)

	// DAO + repository.
	d := dao.New()
	tradeRepo := trade.NewTradeRepository(gdb, d, dccService, cfg.Kafka.TopicTeamSuccess, cfg.Kafka.TopicTeamRefund)

	// activity RPC client (lock-order trial callback).
	activityConn, err := yukino_rpc.Dial(cfg.RPC.ActivityTarget, yukino_rpc.WithTimeout(cfg.RPC.Timeout))
	if err != nil {
		log.Fatalf("[trade] failed to connect to the activity service: %v", err)
	}
	defer activityConn.Close()
	activityCli := rpc.NewActivityClient(activityConn)

	// Trade port + task service.
	port := trade.NewTradePort(redis, producer, cfg.Notify.CallbackTimeout, cfg.Notify.HTTPLockWait, cfg.Notify.HTTPLockLease, cfg.Notify.CallbackURLs...)
	taskService := trade.NewTradeTaskService(tradeRepo, port, cfg.Notify.MaxRetry)

	// Rule chains + strategies.
	lockChain := trade.NewLockRuleChain(tradeRepo)
	settlementChain := trade.NewSettlementRuleChain(tradeRepo)
	// Domain services.
	lockService := trade.NewTradeLockOrderService(tradeRepo, lockChain)
	settlementService := trade.NewTradeSettlementOrderService(tradeRepo, settlementChain, taskService)
	refundService := trade.NewTradeRefundOrderService(tradeRepo, taskService)

	// RPC service.
	tradeServer := rpc.NewTradeServer(lockService, settlementService, refundService, activityCli, cfg.Notify.CallbackURLs...)
	rpcServer, err := bootstrap.ServeRPC(cfg.Service.RPCAddr, api.TradeServiceName, tradeServer)
	if err != nil {
		log.Fatalf("[trade] failed to start the RPC service: %v", err)
	}

	var jobs sync.WaitGroup
	jobs.Go(func() { runNotifyJob(ctx, cfg, redis, taskService) })

	// Metrics / health.
	metricsSrv, err := metrics.Server(cfg.Service.MetricsAddr)
	if err != nil {
		log.Fatalf("[trade] failed to start the metrics service: %v", err)
	}

	// Wait for the shutdown signal.
	<-ctx.Done()
	log.Printf("[trade] shutdown signal received, starting graceful stop")
	rpcServer.GracefulStop()
	jobs.Wait()
	taskService.Wait()
	metrics.Shutdown(metricsSrv)
	log.Printf("[trade] stopped")
}

// runNotifyJob periodically executes pending tasks under a distributed lock.
func runNotifyJob(ctx context.Context, cfg *config.Config, redis *redisx.RedisService, taskService *trade.TradeTaskService) {
	ticker := time.NewTicker(cfg.Notify.JobInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			lock := redis.NewLock(cfg.Notify.JobLockKey)
			lockCtx, cancel := context.WithTimeout(ctx, 110*time.Second)
			acquired, err := lock.TryLock(lockCtx, 3*time.Second, 2*time.Minute)
			if err != nil {
				log.Printf("[trade] scheduled job failed to acquire the lock: %v", err)
				cancel()
				continue
			}
			if !acquired {
				cancel()
				continue
			}
			result, err := taskService.ExecNotifyJob(lockCtx)
			if err != nil {
				log.Printf("[trade] scheduled job: notify group-buy task failed: %v", err)
			} else {
				log.Printf("[trade] scheduled job: notify complete result:%v", result)
			}
			if err := lock.Unlock(context.WithoutCancel(ctx)); err != nil {
				log.Printf("[trade] scheduled job failed to release the lock: %v", err)
			}
			cancel()
		}
	}
}
