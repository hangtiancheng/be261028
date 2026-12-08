package trade

import (
	"context"
	"log"

	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/hangtiancheng/be261028/internal/types"
)

// TradeTaskService dispatches notification tasks and records delivery status.
type TradeTaskService struct {
	repo     *TradeRepository
	port     *TradePort
	maxRetry int
}

// NewTradeTaskService sets the failure threshold for notification attempts.
func NewTradeTaskService(repo *TradeRepository, port *TradePort, maxRetry int) *TradeTaskService {
	if maxRetry <= 0 {
		maxRetry = 4
	}
	return &TradeTaskService{repo: repo, port: port, maxRetry: maxRetry}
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

// ExecNotifyJobTask runs a single notify task (used by the async settlement/refund
// callback path).
func (s *TradeTaskService) ExecNotifyJobTask(ctx context.Context, task *NotifyTaskEntity) (map[string]int, error) {
	log.Printf("[trade] notify job - executing callback notify for teamId:%s notifyTaskId:%d", task.TeamId, task.Id)
	return s.execNotifyJobList(ctx, []*NotifyTaskEntity{task})
}

func (s *TradeTaskService) execNotifyJobList(ctx context.Context, tasks []*NotifyTaskEntity) (map[string]int, error) {
	successCount, errorCount, retryCount := 0, 0, 0
	for _, task := range tasks {
		response, err := s.port.GroupBuyNotify(ctx, task)
		if err != nil {
			log.Printf("[trade] notify job - callback notify error teamId:%s err:%v", task.TeamId, err)
			metrics.NotifyTasksTotal.WithLabelValues("error").Inc()
			continue
		}
		switch response {
		case types.NotifyTaskSuccess:
			n, err := s.repo.UpdateNotifyTaskStatusSuccess(ctx, task.Id)
			if err != nil {
				log.Printf("[trade] notify job - failed to mark task success id:%d err:%v", task.Id, err)
			} else if n == 1 {
				successCount++
				metrics.NotifyTasksTotal.WithLabelValues("success").Inc()
			}
		case types.NotifyTaskError:
			if task.NotifyCount > s.maxRetry {
				n, err := s.repo.UpdateNotifyTaskStatusError(ctx, task.Id)
				if err != nil {
					log.Printf("[trade] notify job - failed to mark task error id:%d err:%v", task.Id, err)
				} else if n == 1 {
					errorCount++
					metrics.NotifyTasksTotal.WithLabelValues("error").Inc()
				}
			} else {
				n, err := s.repo.UpdateNotifyTaskStatusRetry(ctx, task.Id)
				if err != nil {
					log.Printf("[trade] notify job - failed to mark task retry id:%d err:%v", task.Id, err)
				} else if n == 1 {
					retryCount++
					metrics.NotifyTasksTotal.WithLabelValues("retry").Inc()
				}
			}
		default:
			// NotifyTaskPending: lock not acquired or callback failed; leave pending.
			metrics.NotifyTasksTotal.WithLabelValues("null").Inc()
		}
	}
	return map[string]int{
		"waitCount":    len(tasks),
		"successCount": successCount,
		"errorCount":   errorCount,
		"retryCount":   retryCount,
	}, nil
}
