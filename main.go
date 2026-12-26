package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const version = "0.0.2"

type config struct {
	listen, proc, passwd, socket string
	port                         int
	interval                     time.Duration
	command, demo, once          bool
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errOut io.Writer) int {
	var c config
	f := flag.NewFlagSet("gpu-workload-exporter", flag.ContinueOnError)
	f.SetOutput(errOut)
	showVersion := f.Bool("version", false, "Print the exporter version")
	f.StringVar(&c.listen, "listen", "127.0.0.1", "Bind address")
	f.IntVar(&c.port, "port", 9837, "Metrics port")
	interval := f.Float64("interval", 5, "Polling period in seconds (minimum 1)")
	f.StringVar(&c.proc, "proc", "/proc", "Host procfs path")
	f.StringVar(&c.passwd, "passwd", "/etc/passwd", "Host passwd file")
	f.StringVar(&c.socket, "docker-socket", "", "Unix socket for optional Docker image lookup")
	f.BoolVar(&c.command, "include-command", false, "Expose full unredacted argv in output")
	f.BoolVar(&c.once, "once", false, "Print one JSON snapshot and exit")
	f.BoolVar(&c.demo, "demo", false, "Use synthetic data without host or GPU access")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(out, version)
		return 0
	}
	if f.NArg() > 0 || c.port < 1 || c.port > 65535 || math.IsNaN(*interval) || *interval < 1 || *interval >= float64(math.MaxInt64)/float64(time.Second) {
		fmt.Fprintln(errOut, "Expected port 1..65535, interval >= 1 second and no positional arguments")
		return 2
	}
	c.interval = time.Duration(*interval * float64(time.Second))
	logger := log.New(errOut, "", log.LstdFlags)
	if c.command {
		logger.Print("Full command lines enabled. Output may contain secrets.")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var reader gpuReader
	if c.demo {
		logger.Print("Demo mode uses synthetic process data.")
	} else {
		reader = newReader()
		defer reader.close()
	}
	initial := c.sample(ctx, reader)
	if c.once {
		if err := json.NewEncoder(out).Encode(initial); err != nil {
			logger.Print(err)
			return 1
		}
		if initial.failed() {
			return 1
		}
		return 0
	}
	if err := serve(ctx, c, reader, initial, logger); err != nil {
		logger.Print(err)
		return 1
	}
	return 0
}

func handler(col *collector) http.Handler {
	registry := prometheus.NewRegistry()
	registry.MustRegister(col)
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	return mux
}

func serve(ctx context.Context, c config, reader gpuReader, initial *snapshot, logger *log.Logger) error {
	col := newCollector(c, initial)
	listener, err := net.Listen("tcp", net.JoinHostPort(c.listen, strconv.Itoa(c.port)))
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler(col), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 1 * time.Minute}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	logger.Printf("Serving /metrics on %s", listener.Addr())
	failed := map[string]bool{}
	timer := time.NewTimer(c.interval)
	defer timer.Stop()
	for {
		for name, errs := range col.current.Load().Errors {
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
			col.current.Store(c.sample(ctx, reader))
			timer.Reset(c.interval)
		}
	}
}
