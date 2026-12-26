package trade

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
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
	callbacks  []string
}

// NewTradePort wires the port.
func NewTradePort(redis *redisx.RedisService, producer *kafkax.Producer, callbackTimeout, lockWait, lockLease time.Duration, callbacks ...string) *TradePort {
	return &TradePort{
		redis:      redis,
		producer:   producer,
		httpClient: &http.Client{Timeout: callbackTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		lockWait:   lockWait, callbacks: callbacks,
		lockLease: lockLease,
	}
}

// deliver sends a single attempt. The caller holds the lock through status persistence.
func (p *TradePort) deliver(ctx context.Context, task *NotifyTaskEntity) error {
	ctx, cancel := context.WithTimeout(ctx, p.httpClient.Timeout)
	defer cancel()
	switch task.NotifyType {
	case types.NotifyTypeHTTP:
		if !slices.Contains(p.callbacks, task.NotifyUrl) {
			return fmt.Errorf("unapproved callback endpoint")
		}
		body, err := p.httpNotify(ctx, task.NotifyUrl, task.ParameterJson)
		if err != nil {
			return err
		}
		if strings.TrimSpace(body) != "success" {
			return fmt.Errorf("callback did not acknowledge delivery")
		}
		return nil
	case types.NotifyTypeKafka:
		return p.producer.Publish(ctx, task.KafkaTopic, []byte(task.ParameterJson))
	default:
		return fmt.Errorf("unknown notification transport")
	}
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
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("callback status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
	if len(data) > 1024 {
		return "", fmt.Errorf("callback response exceeds 1 KiB")
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}
