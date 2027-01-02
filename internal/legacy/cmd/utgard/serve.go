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

	hp "github.com/bpradana/utgard/internal/legacy"
	"github.com/bpradana/utgard/internal/legacy/alerts"
)

type console struct{ log *slog.Logger }

func (console) Destination() string { return "local-console" }

func (command console) Send(ctx context.Context, alert alerts.Alert) error {
	command.log.InfoContext(ctx, "alert", "kind", alert.Kind, "signal", alert.Signal,
		"severity", [...]string{"info", "warning", "high", "critical"}[alert.Severity],
		"client", alert.Event.ClientRef, "journey", alert.Event.Journey, "depth", alert.Event.Depth,
		"evidence", alert.Evidence, "guidance", alert.Guidance, "reason", alert.Reason, "count",
		alert.Count, "window", alert.Window)

	return nil
}

func (command console) Observe(ctx context.Context, event hp.Event) {
	command.log.InfoContext(ctx, "event", "kind", event.Kind, "method", event.Method, "status", event.Status,
		"client", event.ClientRef, "journey", event.Journey, "step", event.Step, "parent", event.Parent,
		"edge", event.Edge, "depth", event.Depth, "scenario", event.Scenario, "resource", event.Resource,
		"entity", event.EntityRef, "signals", event.Signals, "behavior", event.Behavior)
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
	command := console{slog.New(slog.NewJSONHandler(out, nil))}

	worker, err := alerts.New(alerts.Config{
		Service: "utgard", Environment: "preview", Notifiers: []alerts.Notifier{command},
		Metric: func(kind string, _ time.Duration) {
			if kind != "delivered" {
				command.log.Info("delivery", "outcome", kind)
			}
		},
	})
	if err != nil {
		return nil, nil, cliFailure("create alert engine", err)
	}

	return []hp.Option{hp.WithClientID(demoClient), hp.WithObserver(hp.Multi(command, worker))}, worker, nil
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

	engine, err := hp.New(opts...)
	if err != nil {
		return cliFailure("create engine", err)
	}

	if worker != nil {
		worker.StartContext(parent)

		defer func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
			defer cancel()

			err = errors.Join(err, worker.Close(ctx))
		}()
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := http.Server{
		Addr: "127.0.0.1:9080", Handler: engine, ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}
	done := make(chan error, 1)

	go func() { done <- srv.ListenAndServe() }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(parent), 6*time.Second)
		defer cancel()

		return cliFailure("shutdown", srv.Shutdown(shutdown))
	}
}
