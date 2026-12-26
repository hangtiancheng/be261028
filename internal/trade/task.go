package trade

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/hangtiancheng/be261028/internal/infra/metrics"
)

// TradeTaskService dispatches notification tasks and records delivery status.
type TradeTaskService struct {
	repo     *TradeRepository
	port     *TradePort
	maxRetry int
	workers  sync.WaitGroup
	slots    chan struct{}
}

// NewTradeTaskService sets the failure threshold for notification attempts.
func NewTradeTaskService(repo *TradeRepository, port *TradePort, maxRetry int) *TradeTaskService {
	if maxRetry <= 0 {
		maxRetry = 4
	}
	return &TradeTaskService{repo: repo, port: port, maxRetry: maxRetry, slots: make(chan struct{}, 16)}
}

// ExecNotifyJob runs all unexecuted notify tasks (the scheduled job entry point).
func (s *TradeTaskService) ExecNotifyJob(ctx context.Context) (map[string]int, error) {
	log.Printf("[trade] notify job - executing callback notify tasks")
	tasks, err := s.repo.QueryUnExecutedNotifyTaskList(ctx)
	if err != nil {
		return nil, err
	}
	return s.execNotifyJobList(ctx, tasks)
}

// Dispatch bounds immediate work. Excess tasks remain in the durable outbox.
func (s *TradeTaskService) Dispatch(task *NotifyTaskEntity) {
	if task == nil {
		return
	}
	select {
	case s.slots <- struct{}{}:
		s.workers.Go(func() {
			defer func() { <-s.slots }()
			ctx, cancel := context.WithTimeout(context.Background(), s.port.lockWait+s.port.lockLease)
			defer cancel()
			if _, err := s.execNotifyJobList(ctx, []*NotifyTaskEntity{task}); err != nil {
				log.Printf("[trade] async dispatch: %v", err)
			}
		})
	default:
	}
}

// Wait drains immediate attempts after RPC handlers have stopped.
func (s *TradeTaskService) Wait() { s.workers.Wait() }

func (s *TradeTaskService) execNotifyJobList(ctx context.Context, tasks []*NotifyTaskEntity) (map[string]int, error) {
	counts := map[string]int{"waitCount": len(tasks), "successCount": 0, "retryCount": 0, "errorCount": 0, "skippedCount": 0}
	var errs []error
	for _, t := range tasks {
		if ctx.Err() != nil {
			return counts, ctx.Err()
		}
		result, err := s.attempt(ctx, t)
		if err != nil {
			errs = append(errs, err)
			result = "error"
		}
		counts[result+"Count"]++
		metrics.NotifyTasksTotal.WithLabelValues(result).Inc()
	}
	return counts, errors.Join(errs...)
}

func (s *TradeTaskService) attempt(ctx context.Context, t *NotifyTaskEntity) (string, error) {
	lock := s.port.redis.NewLock(t.LockKey())
	ok, err := lock.TryLock(ctx, s.port.lockWait, s.port.lockLease)
	if err != nil || !ok {
		return "skipped", err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err := lock.Unlock(cleanup); err != nil {
			log.Printf("[trade] unlock notification %d: %v", t.Id, err)
		}
	}()
	pending, err := s.repo.dao.PendingAttempt(ctx, s.repo.db, t.Id, t.NotifyCount)
	if err != nil || !pending || ctx.Err() != nil {
		return "skipped", err
	}
	err = s.port.deliver(ctx, t)
	if ctx.Err() != nil {
		return "skipped", ctx.Err()
	}
	if err != nil {
		log.Printf("[trade] notify task %d failed: %v", t.Id, err)
	}
	status, outcome := attemptResult(t.NotifyCount, s.maxRetry, err)
	return outcome, s.repo.dao.FinishAttempt(ctx, s.repo.db, t.Id, t.NotifyCount, status)
}

func attemptResult(previous, retries int, err error) (int, string) {
	if err == nil {
		return 1, "success"
	}
	if previous >= retries {
		return 3, "error"
	}
	return 2, "retry"
}
