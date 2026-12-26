package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/wklee610/gpu-workload-exporter/internal/metrics"
	"github.com/wklee610/gpu-workload-exporter/internal/workload"
)

func serve(ctx context.Context, c config, latest *workload.Snapshot, logger *log.Logger) error {
	col := metrics.New(version, c.sampler.Demo, c.sampler.IncludeCommand, latest)
	listener, err := net.Listen("tcp", net.JoinHostPort(c.listen, strconv.Itoa(c.port)))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           col.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	logger.Printf("Serving /metrics on %s", listener.Addr())
	failed := map[string]bool{}
	timer := time.NewTimer(c.sampler.Interval)
	defer timer.Stop()
	for {
		for name, errs := range latest.Errors {
			if len(errs) > 0 && !failed[name] {
				logger.Printf("%s: %s", name, errs[0])
			}
			if len(errs) == 0 && failed[name] {
				logger.Printf("%s recovered", name)
			}
			failed[name] = len(errs) > 0
		}
		select {
		case <-ctx.Done():
			deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return server.Shutdown(deadline)
		case err := <-done:
			return err
		case <-timer.C:
			latest = c.sampler.Sample(ctx)
			col.Update(latest)
			timer.Reset(c.sampler.Interval)
		}
	}
}
