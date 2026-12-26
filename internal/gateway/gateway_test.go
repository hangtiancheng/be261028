package gateway

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hangtiancheng/be261028/internal/api"
	yukino_http "github.com/hangtiancheng/yukino.go/libs/yukino_http"
)

// TestBodyLimitBoundsRequestSize pins the hardening fix: yukino_http's BindJSON
// has no built-in size limit, so the gateway wraps bodies in an
// http.MaxBytesReader. Oversized bodies must fail at bind time; normal bodies
// must be unaffected.
func TestBodyLimitBoundsRequestSize(t *testing.T) {
	app := yukino_http.New()
	g := &Gateway{}
	app.Use(g.bodyLimit())
	app.Post("/echo", func(ctx *yukino_http.Context, next func()) {
		var payload struct {
			Data string `json:"data"`
		}
		if err := ctx.BindJSON(&payload); err != nil {
			ctx.JSON(&api.Response{Code: "ERROR", Info: "body rejected"})
			return
		}
		ctx.JSON(&api.Response{Code: "0000", Info: "ok"})
	})

	// An oversized body must be rejected at bind time.
	large := strings.Repeat("a", maxBodyBytes+1024)
	req := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader([]byte(`{"data":"`+large+`"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "body rejected") {
		t.Fatalf("oversized body was not rejected: %s", rec.Body.String())
	}

	// A normal body must still bind successfully.
	req = httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader([]byte(`{"data":"hello"}`)))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"0000"`) {
		t.Fatalf("normal body was rejected: %s", rec.Body.String())
	}
}

func TestRateLimiterBlocksWithinInterval(t *testing.T) {
	rl := NewRateLimiter(time.Second)
	if !rl.Allow("u1") {
		t.Fatal("first call should pass")
	}
	if rl.Allow("u1") {
		t.Fatal("second call within the interval should be blocked")
	}
	if !rl.Allow("u2") {
		t.Fatal("different key should pass")
	}
	if !rl.Allow("") {
		t.Fatal("empty key should always pass")
	}
}

// TestRateLimiterEvictsExpiredEntries verifies that expired keys are swept.
func TestRateLimiterEvictsExpiredEntries(t *testing.T) {
	rl := NewRateLimiter(10 * time.Millisecond)
	for i := 0; i < 100; i++ {
		if !rl.Allow(fmt.Sprintf("user-%d", i)) {
			t.Fatalf("first call for user-%d should be allowed", i)
		}
	}
	rl.mu.Lock()
	size := len(rl.last)
	rl.mu.Unlock()
	if size != 100 {
		t.Fatalf("map size = %d, want 100", size)
	}

	// Let entries expire and force a sweep by zeroing lastCleanup.
	time.Sleep(15 * time.Millisecond)
	rl.mu.Lock()
	rl.lastCleanup = time.Time{}
	rl.mu.Unlock()

	if !rl.Allow("user-0") {
		t.Fatal("expired key should be allowed again")
	}
	rl.mu.Lock()
	size = len(rl.last)
	rl.mu.Unlock()
	if size != 1 {
		t.Errorf("map size after sweep = %d, want 1 (only the refreshed key)", size)
	}
}

// TestRateLimiterEvictsAtCap verifies the size-cap path also triggers a sweep.
func TestRateLimiterEvictsAtCap(t *testing.T) {
	rl := NewRateLimiter(time.Millisecond)
	// Exceeding the entry cap triggers a sweep; expired entries must be removed
	// so the map size stays bounded.
	for round := 0; round < 3; round++ {
		for i := 0; i < limiterMaxEntries+100; i++ {
			rl.Allow(fmt.Sprintf("round-%d-user-%d", round, i))
		}
		time.Sleep(2 * time.Millisecond)
	}
	rl.mu.Lock()
	size := len(rl.last)
	rl.mu.Unlock()
	if size > limiterMaxEntries+100 {
		t.Errorf("map size = %d, expected bounded by cap + last round", size)
	}
}

func TestAdminProtection(t *testing.T) {
	for _, tc := range []struct {
		remote, password, provided string
		want                       int
	}{
		{"127.0.0.1:4321", "", "", 200}, {"192.0.2.1:4321", "", "", 403}, {"127.0.0.1:4321", "secret", "", 401}, {"192.0.2.1:4321", "secret", "wrong", 401}, {"192.0.2.1:4321", "secret", "secret", 200},
	} {
		app := yukino_http.New()
		g := &Gateway{adminPassword: tc.password}
		app.Get("/admin", g.admin(func(c *yukino_http.Context) { c.JSON(api.OK(true)) }))
		req := httptest.NewRequest("GET", "/admin", nil)
		req.RemoteAddr = tc.remote
		if tc.provided != "" {
			req.SetBasicAuth("admin", tc.provided)
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("status %d, want %d", rec.Code, tc.want)
		}
	}
}

func TestRejectInvalidRequestsBeforeRPC(t *testing.T) {
	app := yukino_http.New()
	New(nil, nil, nil, nil).Register(app)
	for _, body := range []string{`null`, `{}`, `{}{}`, `{"userId":"test","typo":true}`, `{"userId":"test"}` + strings.Repeat(" ", maxBodyBytes), `{"userId":"a b"}`} {
		req := httptest.NewRequest("POST", "/api/v1/gbm/index/query_group_buy_market_config", strings.NewReader(body))
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), `"0002"`) {
			t.Fatalf("invalid body accepted: %s", rec.Body.String())
		}
	}
}
func TestRateLimiterHardCap(t *testing.T) {
	r := NewRateLimiter(time.Hour)
	for i := range limiterMaxEntries {
		if !r.Allow(fmt.Sprint(i)) {
			t.Fatal("rejected too soon")
		}
	}
	if r.Allow("extra") || len(r.last) != limiterMaxEntries {
		t.Fatal("live keys exceeded capacity")
	}
}
