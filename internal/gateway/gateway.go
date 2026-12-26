// Package gateway serves the public HTTP API and delegates to activity and trade over RPC.
package gateway

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/rpc"
	"github.com/hangtiancheng/be261028/internal/types"
	yukino_http "github.com/hangtiancheng/yukino.go/libs/yukino_http"
)

// Gateway wires the RPC clients and cross-cutting concerns for the HTTP handlers.
type Gateway struct {
	activity      *rpc.ActivityClient
	trade         *rpc.TradeClient
	dcc           *dcc.DCC
	redis         *redisx.RedisService
	indexLimiter  *RateLimiter
	adminPassword string
}

// New builds a Gateway.
func New(activity *rpc.ActivityClient, trade *rpc.TradeClient, dc *dcc.DCC, redis *redisx.RedisService) *Gateway {
	return &Gateway{
		adminPassword: os.Getenv("BE_ADMIN_PASSWORD"),
		activity:      activity,
		trade:         trade,
		dcc:           dc,
		redis:         redis,
		indexLimiter:  NewRateLimiter(time.Second), // 1 request per second per user ID
	}
}

// Register attaches the API routes to the HTTP server.
func (g *Gateway) Register(app *yukino_http.Application) {
	// Same-origin clients use the gateway or the development proxy.
	app.Use(g.traceId(), g.bodyLimit())

	// Activity administration (AdminController: /api/v1/admin).
	admin := app.Router("/api/v1/admin")
	admin.Post("/activity/create", g.admin(g.createActivity))
	admin.Post("/activity/update", g.admin(g.updateActivity))
	admin.Post("/activity/delete/:activityId", g.admin(g.deleteActivity))
	admin.Get("/activity/detail/:activityId", g.admin(g.getActivityDetail))
	admin.Get("/activity/list", g.admin(g.getActivityList))
	admin.Post("/activity/enable/:activityId", g.admin(g.enableActivity))
	admin.Post("/activity/disable/:activityId", g.admin(g.disableActivity))

	// Dynamic config (DCCController: /api/v1/gbm/dcc).
	dccGroup := app.Router("/api/v1/gbm/dcc")
	dccGroup.Get("/config", g.admin(g.getConfig))
	dccGroup.Post("/update_config", g.admin(g.updateConfig))

	// Market index (MarketIndexController: /api/v1/gbm/index).
	indexGroup := app.Router("/api/v1/gbm/index")
	indexGroup.Post("/query_group_buy_market_config", g.handle(g.queryGroupBuyMarketConfig))

	// Market trade (MarketTradeController: /api/v1/gbm/trade).
	tradeGroup := app.Router("/api/v1/gbm/trade")
	tradeGroup.Post("/lock_market_pay_order", g.handle(g.lockMarketPayOrder))
	tradeGroup.Post("/settlement_market_pay_order", g.handle(g.settlementMarketPayOrder))
	tradeGroup.Post("/refund_market_pay_order", g.handle(g.refundMarketPayOrder))

	// Test callback (TestApiClientController: /api/v1/test).
	testGroup := app.Router("/api/v1/test")
	testGroup.Post("/group_buy_notify", g.handle(g.groupBuyNotify))
}

// Administration is loopback-only in demo mode. Set a password behind a trusted TLS proxy.
func (g *Gateway) admin(h func(*yukino_http.Context)) yukino_http.Middleware {
	return g.handle(func(ctx *yukino_http.Context) {
		ctx.Set("Cache-Control", "no-store")
		if g.adminPassword == "" {
			host, _, _ := net.SplitHostPort(ctx.Request.RemoteAddr)
			if !net.ParseIP(host).IsLoopback() {
				ctx.SetStatus(http.StatusForbidden)
				ctx.JSON(api.Fail("ERROR", "Local administration only"))
				return
			}
		} else {
			user, password, ok := ctx.Request.BasicAuth()
			if !ok || user != "admin" || subtle.ConstantTimeCompare([]byte(password), []byte(g.adminPassword)) != 1 {
				ctx.Set("WWW-Authenticate", `Basic realm="be261028", charset="UTF-8"`)
				ctx.SetStatus(http.StatusUnauthorized)
				ctx.JSON(api.Fail("ERROR", "Administrator credentials required"))
				return
			}
		}
		h(ctx)
	})
}

// handle wraps a handler to record HTTP metrics.
func (g *Gateway) handle(h func(ctx *yukino_http.Context)) yukino_http.Middleware {
	return func(ctx *yukino_http.Context, next func()) {
		h(ctx)
		route := strings.TrimSuffix(ctx.Path, "/")
		if ctx.Param("activityId") != "" {
			route = route[:strings.LastIndex(route, "/")+1] + ":activityId"
		}
		metrics.HTTPRequestsTotal.WithLabelValues(route, strconv.Itoa(ctx.Status)).Inc()
		if next != nil {
			next()
		}
	}
}

// ---- admin handlers ----

func (g *Gateway) createActivity(ctx *yukino_http.Context) {
	var req api.ActivityManageRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(adminFail("create activity failed", err))
		return
	}
	reply, err := g.activity.CreateActivity(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(adminFail("create activity failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) updateActivity(ctx *yukino_http.Context) {
	var req api.ActivityManageRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(adminFail("update activity failed", err))
		return
	}
	reply, err := g.activity.UpdateActivity(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(adminFail("update activity failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) deleteActivity(ctx *yukino_http.Context) {
	activityId, ok := parseActivityId(ctx)
	if !ok {
		ctx.JSON(adminFail("delete activity failed", errInvalidActivityId))
		return
	}
	reply, err := g.activity.DeleteActivity(ctx.Request.Context(), &api.ActivityIdRequest{ActivityId: activityId})
	if err != nil {
		ctx.JSON(adminFail("delete activity failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) getActivityDetail(ctx *yukino_http.Context) {
	activityId, ok := parseActivityId(ctx)
	if !ok {
		ctx.JSON(adminFail("get activity detail failed", errInvalidActivityId))
		return
	}
	reply, err := g.activity.GetActivityDetail(ctx.Request.Context(), &api.ActivityIdRequest{ActivityId: activityId})
	if err != nil {
		ctx.JSON(adminFail("get activity detail failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) getActivityList(ctx *yukino_http.Context) {
	reply, err := g.activity.GetActivityList(ctx.Request.Context())
	if err != nil {
		ctx.JSON(&api.Response{Code: "ERROR", Info: "get activity list failed"})
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) enableActivity(ctx *yukino_http.Context) {
	activityId, ok := parseActivityId(ctx)
	if !ok {
		ctx.JSON(adminFail("enable activity failed", errInvalidActivityId))
		return
	}
	reply, err := g.activity.EnableActivity(ctx.Request.Context(), &api.ActivityIdRequest{ActivityId: activityId})
	if err != nil {
		ctx.JSON(adminFail("enable activity failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) disableActivity(ctx *yukino_http.Context) {
	activityId, ok := parseActivityId(ctx)
	if !ok {
		ctx.JSON(adminFail("disable activity failed", errInvalidActivityId))
		return
	}
	reply, err := g.activity.DisableActivity(ctx.Request.Context(), &api.ActivityIdRequest{ActivityId: activityId})
	if err != nil {
		ctx.JSON(adminFail("disable activity failed", err))
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

// ---- DCC handler ----

func (g *Gateway) getConfig(ctx *yukino_http.Context) {
	values, err := g.dcc.Snapshot(ctx.Request.Context(), g.redis)
	if err != nil {
		ctx.JSON(api.Fail("0001", "Configuration unavailable"))
		return
	}
	ctx.JSON(api.OK(values))
}

func (g *Gateway) updateConfig(ctx *yukino_http.Context) {
	var input struct {
		Key   string  `json:"key"`
		Value *string `json:"value"`
	}
	if bindJSON(ctx, &input) != nil || input.Value == nil || !dcc.Valid(input.Key, *input.Value) {
		ctx.JSON(api.Fail("0002", "Invalid configuration key or value"))
		return
	}
	key, value := input.Key, *input.Value
	if err := g.dcc.Publish(ctx.Request.Context(), g.redis, key, value); err != nil {
		ctx.JSON(&api.Response{Code: types.ResponseUnError.Code, Info: types.ResponseUnError.Info, Data: false})
		return
	}
	ctx.JSON(&api.Response{Code: types.ResponseSuccess.Code, Info: types.ResponseSuccess.Info, Data: true})
}

// ---- index handler ----

func (g *Gateway) queryGroupBuyMarketConfig(ctx *yukino_http.Context) {
	var req api.GoodsMarketRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(api.Fail("0002", errInvalidBody.Error()))
		return
	}
	// Allow one request per second per user ID.
	if !types.ValidID(req.UserId, 64) {
		ctx.JSON(api.Fail("0002", "Invalid user ID"))
		return
	}
	if !g.indexLimiter.Allow(req.UserId) {
		ctx.JSON(&api.Response{Code: types.ResponseRateLimiter.Code, Info: types.ResponseRateLimiter.Info})
		return
	}
	reply, err := g.activity.QueryGroupBuyMarketConfig(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(&api.Response{Code: types.ResponseUnError.Code, Info: types.ResponseUnError.Info})
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

// ---- trade handlers ----

func (g *Gateway) lockMarketPayOrder(ctx *yukino_http.Context) {
	var req api.LockMarketPayOrderRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(api.Fail("0002", errInvalidBody.Error()))
		return
	}
	reply, err := g.trade.LockMarketPayOrder(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(&api.Response{Code: types.ResponseUnError.Code, Info: types.ResponseUnError.Info})
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) settlementMarketPayOrder(ctx *yukino_http.Context) {
	var req api.SettlementMarketPayOrderRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(api.Fail("0002", errInvalidBody.Error()))
		return
	}
	reply, err := g.trade.SettlementMarketPayOrder(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(&api.Response{Code: types.ResponseUnError.Code, Info: types.ResponseUnError.Info})
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

func (g *Gateway) refundMarketPayOrder(ctx *yukino_http.Context) {
	var req api.RefundMarketPayOrderRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.JSON(api.Fail("0002", errInvalidBody.Error()))
		return
	}
	reply, err := g.trade.RefundMarketPayOrder(ctx.Request.Context(), &req)
	if err != nil {
		ctx.JSON(&api.Response{Code: types.ResponseUnError.Code, Info: types.ResponseUnError.Info})
		return
	}
	ctx.JSON(toResponse(&reply.RPCResult, reply.Data))
}

// ---- test handler ----

// groupBuyNotify simulates a successful third-party callback for the storefront demo.
func (g *Gateway) groupBuyNotify(ctx *yukino_http.Context) {
	var req api.NotifyRequestDTO
	if err := bindJSON(ctx, &req); err != nil {
		ctx.String("error")
		return
	}
	ctx.String("success")
}

// ---- middleware ----

// maxBodyBytes caps the size of inbound JSON request bodies.
const maxBodyBytes = 1 << 20

// bodyLimit wraps the request body in an http.MaxBytesReader so oversized
// bodies fail at bind time with an error response instead of being buffered.
func (g *Gateway) bodyLimit() yukino_http.Middleware {
	return func(ctx *yukino_http.Context, next func()) {
		if ctx.Request.Body != nil {
			ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBodyBytes)
		}
		next()
	}
}

var errInvalidBody = errors.New("invalid JSON body")

// Decode exactly one object and read through EOF so trailing data cannot bypass the limit.
func bindJSON[T any](ctx *yukino_http.Context, dst *T) error {
	decoder := json.NewDecoder(ctx.Request.Body)
	decoder.DisallowUnknownFields()
	var value *T
	if decoder.Decode(&value) != nil || value == nil || decoder.Decode(new(any)) != io.EOF {
		return errInvalidBody
	}
	*dst = *value
	return nil
}

// traceId attaches a request-scoped trace ID.
func (g *Gateway) traceId() yukino_http.Middleware {
	return func(ctx *yukino_http.Context, next func()) {
		traceId := ctx.Get("trace-id")
		if !types.ValidID(traceId, 64) {
			traceId = newTraceId()
		}
		ctx.Set("trace-id", traceId)
		ctx.State["trace-id"] = traceId
		next()
	}
}

// ---- helpers ----

func toResponse(result *api.RPCResult, data any) *api.Response {
	return &api.Response{Code: result.Code, Info: result.Info, Data: data}
}

func adminFail(prefix string, err error) *api.Response {
	msg := "service unavailable"
	if err == errInvalidBody || err == errInvalidActivityId {
		msg = err.Error()
	}
	return &api.Response{
		Code: "ERROR",
		Info: prefix + ": " + msg,
		Data: &api.ActivityManageResponseDTO{Success: false, ErrorMessage: msg},
	}
}

func parseActivityId(ctx *yukino_http.Context) (int64, bool) {
	id, err := strconv.ParseInt(ctx.Param("activityId"), 10, 64)
	if err != nil || !types.ValidActivityID(id) {
		return 0, false
	}
	return id, true
}

var errInvalidActivityId = &simpleError{"invalid activity id"}

type simpleError struct{ msg string }

func (e *simpleError) Error() string { return e.msg }

// newTraceId generates a random trace ID.
func newTraceId() string {
	const hexChars = "0123456789abcdef"
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	out := make([]byte, 36)
	p := 0
	for i, b := range buf {
		out[p] = hexChars[b>>4]
		out[p+1] = hexChars[b&0x0f]
		p += 2
		if i == 3 || i == 5 || i == 7 || i == 9 {
			out[p] = '-'
			p++
		}
	}
	return string(out)
}

// RateLimiter allows one request per key within an interval and evicts expired entries.
type RateLimiter struct {
	mu          sync.Mutex
	last        map[string]time.Time
	interval    time.Duration
	lastCleanup time.Time
}

const (
	limiterCleanupInterval = time.Minute
	limiterMaxEntries      = 10000
)

// NewRateLimiter builds a limiter with the given per-request interval.
func NewRateLimiter(interval time.Duration) *RateLimiter {
	return &RateLimiter{last: make(map[string]time.Time), interval: interval, lastCleanup: time.Now()}
}

// Allow reports whether the key may proceed and records the access time.
func (r *RateLimiter) Allow(key string) bool {
	if key == "" {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if now.Sub(r.lastCleanup) >= limiterCleanupInterval || (len(r.last) >= limiterMaxEntries && now.Sub(r.lastCleanup) >= min(r.interval, 100*time.Millisecond)) {
		for k, t := range r.last {
			if now.Sub(t) >= r.interval {
				delete(r.last, k)
			}
		}
		r.lastCleanup = now
	}
	if last, ok := r.last[key]; ok && now.Sub(last) < r.interval {
		return false
	}
	if _, exists := r.last[key]; !exists && len(r.last) >= limiterMaxEntries {
		return false
	}
	r.last[key] = now
	return true
}
