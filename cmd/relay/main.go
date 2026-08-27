package main

import (
	"context"
	stderrors "errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/acme/multipath-quic-relay/internal/application"
	"github.com/acme/multipath-quic-relay/internal/config"
	"github.com/acme/multipath-quic-relay/internal/observability"
	httptransport "github.com/acme/multipath-quic-relay/internal/transport/http"
	"github.com/acme/multipath-quic-relay/pkg/errors"
)

func main() {
	cfg, e := config.Load(os.Getenv("RELAY_CONFIG"))
	if e != nil {
		var cerr *errors.Error
		if !stderrors.As(e, &cerr) {
			cerr = errors.New(errors.Classify(e), "startup", e)
		}
		log := observability.New()
		log.Event(log.Level(e), "startup_failed", map[string]any{"kind": cerr.Kind, "op": cerr.Op, "error": e.Error()})
		os.Exit(1)
	}
	log := observability.New()
	app := application.New()
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: httptransport.New(app).Handler(), ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.ReadTimeout, IdleTimeout: cfg.ReadTimeout}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Event("info", "http_started", map[string]any{"addr": cfg.HTTPAddr})
		if e := srv.ListenAndServe(); e != nil && !stderrors.Is(e, http.ErrServerClosed) {
			log.Event(log.Level(e), "http_failed", map[string]any{"kind": errors.Classify(e), "op": "http.listen", "error": e.Error()})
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
