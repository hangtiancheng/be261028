package trade

import (
	"context"
	"errors"
	"github.com/hangtiancheng/be261028/internal/types"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAttemptResult(t *testing.T) {
	for previous := 0; previous <= 5; previous++ {
		if n, label := attemptResult(previous, 4, nil); n != 1 || label != "success" {
			t.Fatal("success should terminate retries")
		}
		status, label := attemptResult(previous, 4, errors.New("failure"))
		if previous < 4 && (status != 2 || label != "retry") || previous >= 4 && (status != 3 || label != "error") {
			t.Fatalf("failure after %d: %d %s", previous, status, label)
		}
	}
}

func TestCallbackAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want bool
	}{
		{200, "success\n", true}, {200, "ok", false}, {204, "", false}, {307, "success", false}, {500, "success", false}, {200, "success" + strings.Repeat(" ", 1024), false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("invalid request")
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(tc.code)
			_, _ = w.Write([]byte(tc.body))
		}))
		p := NewTradePort(nil, nil, time.Second, 0, 0, srv.URL)
		task := &NotifyTaskEntity{NotifyType: types.NotifyTypeHTTP, NotifyUrl: srv.URL, ParameterJson: "{}"}
		err := p.deliver(context.Background(), task)
		srv.Close()
		if (err == nil) != tc.want {
			t.Errorf("status %d, size %d: %v", tc.code, len(tc.body), err)
		}
		task.NotifyUrl += "/different"
		if err := p.deliver(context.Background(), task); err == nil || !strings.Contains(err.Error(), "unapproved") {
			t.Fatal("allowlist did not reject different path")
		}
	}
}
