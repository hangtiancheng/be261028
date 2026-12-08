package trade

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/hangtiancheng/be261028/internal/infra/kafkax"
	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/types"
)

// TradePort dispatches HTTP callbacks and Kafka messages under a per-team lock.
type TradePort struct {
	redis      *redisx.RedisService
	producer   *kafkax.Producer
	httpClient *http.Client
	lockWait   time.Duration
	lockLease  time.Duration
}

// NewTradePort wires the port.
func NewTradePort(redis *redisx.RedisService, producer *kafkax.Producer, callbackTimeout, lockWait, lockLease time.Duration) *TradePort {
	return &TradePort{
		redis:      redis,
		producer:   producer,
		httpClient: &http.Client{Timeout: callbackTimeout},
		lockWait:   lockWait,
		lockLease:  lockLease,
	}
}

// GroupBuyNotify dispatches one task and returns its delivery result.
func (p *TradePort) GroupBuyNotify(ctx context.Context, task *NotifyTaskEntity) (types.NotifyTaskResult, error) {
	lock := p.redis.NewLock(task.LockKey())
	acquired, err := lock.TryLock(ctx, p.lockWait, p.lockLease)
	if err != nil {
		log.Printf("[trade] notify task failed to acquire the lock lockKey:%s err:%v", task.LockKey(), err)
		return types.NotifyTaskPending, nil
	}
	if !acquired {
		return types.NotifyTaskPending, nil
	}
	defer func() {
		if err := lock.Unlock(ctx); err != nil {
			log.Printf("[trade] notify task failed to release the lock lockKey:%s err:%v", task.LockKey(), err)
		}
	}()

	switch task.NotifyType {
	case types.NotifyTypeHTTP:
		body, err := p.httpNotify(ctx, task.NotifyUrl, task.ParameterJson)
		if err != nil {
			log.Printf("[trade] group-buy HTTP callback failed url:%s err:%v", task.NotifyUrl, err)
			return types.NotifyTaskPending, nil
		}
		return types.NotifyTaskResult(strings.TrimSpace(body)), nil
	case types.NotifyTypeKafka:
		if err := p.producer.Publish(ctx, task.KafkaTopic, []byte(task.ParameterJson)); err != nil {
			log.Printf("[trade] failed to publish Kafka message topic:%s message:%s err:%v", task.KafkaTopic, task.ParameterJson, err)
			return types.NotifyTaskPending, nil
		}
		return types.NotifyTaskSuccess, nil
	}
	return types.NotifyTaskPending, nil
}

// httpNotify POSTs the parameter JSON to the callback URL and returns the body.
func (p *TradePort) httpNotify(ctx context.Context, url, body string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
