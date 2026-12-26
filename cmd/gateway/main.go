// Command gateway serves the public REST API and frontend, forwards requests to
// activity and trade over RPC, and publishes config updates through Redis.
package main

import (
	"context"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"github.com/hangtiancheng/be261028/internal/bootstrap"
	"github.com/hangtiancheng/be261028/internal/gateway"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/rpc"
	yukino_http "github.com/hangtiancheng/yukino.go/libs/yukino_http"
	yukino_rpc "github.com/hangtiancheng/yukino.go/libs/yukino_rpc/pkg/rpc"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	cfg, err := bootstrap.LoadConfig(bootstrap.ConfigPath("configs/gateway.yaml"), "gateway")
	if err != nil {
		log.Fatalf("[gateway] failed to load config: %v", err)
	}
	log.Printf("[gateway] starting service name:%s http:%s", cfg.Service.Name, cfg.Service.HTTPAddr)

	ctx := bootstrap.SignalContext()

	// Redis (used to publish DCC dynamic-config updates).
	redis, err := redisx.New(cfg.Redis)
	if err != nil {
		log.Fatalf("[gateway] failed to connect to Redis: %v", err)
	}
	defer redis.Close()
	dccService := dcc.New(cfg.DCC.Topic, cfg.DCC.Defaults)

	// RPC clients.
	activityConn, err := yukino_rpc.Dial(cfg.RPC.ActivityTarget, yukino_rpc.WithTimeout(cfg.RPC.Timeout))
	if err != nil {
		log.Fatalf("[gateway] failed to connect to the activity service: %v", err)
	}
	defer activityConn.Close()
	tradeConn, err := yukino_rpc.Dial(cfg.RPC.TradeTarget, yukino_rpc.WithTimeout(cfg.RPC.Timeout))
	if err != nil {
		log.Fatalf("[gateway] failed to connect to the trade service: %v", err)
	}
	defer tradeConn.Close()

	activityCli := rpc.NewActivityClient(activityConn)
	tradeCli := rpc.NewTradeClient(tradeConn)

	// HTTP application.
	app := yukino_http.Default()
	gw := gateway.New(activityCli, tradeCli, dccService, redis)
	gw.Register(app)
	mountOps(app)
	mountWeb(app, cfg.Service.WebDir)

	srv := &http.Server{
		Addr:        cfg.Service.HTTPAddr,
		Handler:     http.NewCrossOriginProtection().Handler(app),
		ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		ReadHeaderTimeout: 15 * time.Second,
	}
	go func() {
		log.Printf("[gateway] HTTP listening on %s", cfg.Service.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[gateway] HTTP server error: %v", err)
		}
	}()

	// Wait for the shutdown signal.
	<-ctx.Done()
	log.Printf("[gateway] shutdown signal received, starting graceful stop")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[gateway] HTTP shutdown error: %v", err)
	}
	log.Printf("[gateway] stopped")
}

// mountOps exposes Prometheus metrics and a health probe on the main HTTP port.
func mountOps(app *yukino_http.Application) {
	promHandler := promhttp.Handler()
	app.Get("/metrics", func(ctx *yukino_http.Context, next func()) {
		// TakeOver disables deferred rendering (which would otherwise promote the
		// implicit 404 to 200). Record the real status so the access logger and
		// metrics middleware report 200 instead of a misleading 404.
		ctx.SetStatus(http.StatusOK)
		ctx.TakeOver()
		promHandler.ServeHTTP(ctx.Writer, ctx.Request)
	})
	app.Get("/health", func(ctx *yukino_http.Context, next func()) {
		ctx.JSON(yukino_http.H{"status": "UP"})
	})
}

// mountWeb serves the Vite build. The root route serves index.html directly
// because http.FileServer redirects /index.html to /.
func mountWeb(app *yukino_http.Application, webDir string) {
	if webDir == "" {
		return
	}
	app.Static("/", webDir)
	app.Get("/", func(ctx *yukino_http.Context, next func()) {
		ctx.SetStatus(http.StatusOK)
		ctx.TakeOver()
		http.ServeFile(ctx.Writer, ctx.Request, filepath.Join(webDir, "index.html"))
	})
	log.Printf("[gateway] static frontend dir: %s", webDir)
}
