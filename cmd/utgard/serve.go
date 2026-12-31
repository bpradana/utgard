package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

type console struct{ log *slog.Logger }

func (console) Destination() string { return "local-console" }

func (c console) Send(ctx context.Context, a alerts.Alert) error {
	c.log.InfoContext(ctx, "alert", "kind", a.Kind, "signal", a.Signal,
		"severity", [...]string{"info", "warning", "high", "critical"}[a.Severity],
		"client", a.Event.ClientRef, "journey", a.Event.Journey, "depth", a.Event.Depth,
		"evidence", a.Evidence, "guidance", a.Guidance, "reason", a.Reason, "count", a.Count, "window", a.Window)

	return nil
}

func (c console) Observe(ctx context.Context, v hp.Event) {
	c.log.InfoContext(ctx, "event", "kind", v.Kind, "method", v.Method, "status", v.Status,
		"client", v.ClientRef, "journey", v.Journey, "step", v.Step, "parent", v.Parent,
		"edge", v.Edge, "depth", v.Depth, "scenario", v.Scenario, "resource", v.Resource,
		"entity", v.EntityRef, "signals", v.Signals, "behavior", v.Behavior)
}

// These two untrusted labels exist only in the loopback preview.
func demoClient(_ context.Context, m hp.Metadata) string {
	if m.Header != nil {
		switch m.Header("X-Demo-Client") {
		case "alice":
			return "demo-alice"
		case "bob":
			return "demo-bob"
		}
	}

	return ""
}

func observation(out io.Writer) ([]hp.Option, *alerts.Engine, error) {
	c := console{slog.New(slog.NewJSONHandler(out, nil))}

	w, err := alerts.New(alerts.Config{
		Service: "utgard", Environment: "preview", Notifiers: []alerts.Notifier{c},
		Metric: func(kind string, _ time.Duration) {
			if kind != "delivered" {
				c.log.Info("delivery", "outcome", kind)
			}
		},
	})
	if err != nil {
		return nil, nil, err
	}

	return []hp.Option{hp.WithClientID(demoClient), hp.WithObserver(hp.Multi(c, w))}, w, nil
}

func serve(parent context.Context, out io.Writer, opts []hp.Option, observe bool) (err error) {
	var worker *alerts.Engine

	if observe {
		var extra []hp.Option

		extra, worker, err = observation(out)
		if err != nil {
			return err
		}

		opts = append(opts, extra...)
	}

	e, err := hp.New(opts...)
	if err != nil {
		return err
	}

	if worker != nil {
		worker.Start()

		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			err = errors.Join(err, worker.Close(ctx))
		}()
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := http.Server{Addr: "127.0.0.1:9080", Handler: e, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	done := make(chan error, 1)

	go func() { done <- srv.ListenAndServe() }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()

		return srv.Shutdown(shutdown)
	}
}
