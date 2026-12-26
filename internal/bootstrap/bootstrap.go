// Package bootstrap holds shared startup helpers for the be261028 services:
// config loading, signal handling and RPC server lifecycle.
package bootstrap

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/hangtiancheng/be261028/internal/config"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	yukino_rpc "github.com/hangtiancheng/yukino.go/libs/yukino_rpc/pkg/rpc"
)

// ConfigPath parses the -config flag with the supplied default.
func ConfigPath(defaultPath string) string {
	var path string
	flag.StringVar(&path, "config", defaultPath, "path to the YAML config file")
	flag.Parse()
	if path == "" {
		path = defaultPath
	}
	return path
}

// LoadConfig reads and validates the config file.
func LoadConfig(path, expected string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	if cfg.Service.Name != expected {
		return nil, fmt.Errorf("expected service %s, got %s", expected, cfg.Service.Name)
	}
	for k, v := range cfg.DCC.Defaults {
		if !dcc.Valid(k, v) {
			return nil, fmt.Errorf("invalid DCC default %q", k)
		}
	}
	if cfg.Redis.Addr == "" {
		return nil, fmt.Errorf("redis.addr is required")
	}
	switch cfg.Service.Name {
	case "gateway":
		if cfg.Service.HTTPAddr == "" || cfg.RPC.ActivityTarget == "" || cfg.RPC.TradeTarget == "" {
			return nil, fmt.Errorf("gateway requires HTTP address and both RPC targets")
		}
	case "activity", "trade":
		if cfg.Service.RPCAddr == "" || cfg.Service.MetricsAddr == "" || cfg.MySQL.Database == "" || cfg.MySQL.Host == "" || cfg.MySQL.Port < 1 || cfg.MySQL.Port > 65535 {
			return nil, fmt.Errorf("invalid RPC, metrics or MySQL configuration")
		}
		if cfg.Service.Name == "trade" && (cfg.RPC.ActivityTarget == "" || len(cfg.Kafka.Brokers) == 0) {
			return nil, fmt.Errorf("trade requires activity target and brokers")
		}
	default:
		return nil, fmt.Errorf("unknown service name")
	}
	return cfg, nil
}

// SignalContext returns a context cancelled on SIGINT/SIGTERM.
func SignalContext() context.Context {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	_ = stop
	return ctx
}

// ServeRPC starts a yukino_rpc server on addr with the given service registered
// under name. It returns the server (for graceful stop) once the listener is up.
func ServeRPC(addr, name string, service any) (*yukino_rpc.Server, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen rpc %s: %w", addr, err)
	}
	server := yukino_rpc.NewServer()
	server.Register(name, service)
	go func() {
		if err := server.Serve(lis); err != nil {
			log.Printf("[rpc] %s serve stopped: %v", name, err)
		}
	}()
	log.Printf("[rpc] %s listening on %s", name, addr)
	return server, nil
}
