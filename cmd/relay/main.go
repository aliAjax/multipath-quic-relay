package main

import (
	"context"
	"errors"
	"github.com/acme/multipath-quic-relay/internal/application"
	"github.com/acme/multipath-quic-relay/internal/config"
	"github.com/acme/multipath-quic-relay/internal/observability"
	httptransport "github.com/acme/multipath-quic-relay/internal/transport/http"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, e := config.Load(os.Getenv("RELAY_CONFIG"))
	if e != nil {
		panic(e)
	}
	log := observability.New()
	app := application.New()
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: httptransport.New(app).Handler(), ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.ReadTimeout, IdleTimeout: cfg.ReadTimeout}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Event("info", "http_started", map[string]any{"addr": cfg.HTTPAddr})
		if e := srv.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
			log.Event("error", "http_failed", map[string]any{"error": e.Error()})
			stop()
		}
	}()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	log.Event("info", "shutdown_complete", nil)
	time.Sleep(10 * time.Millisecond)
}
