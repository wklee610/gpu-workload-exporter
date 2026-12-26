// Command gpu-workload-exporter serves Prometheus metrics or prints a single JSON snapshot.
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
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wklee610/gpu-workload-exporter/internal/gpu"
	"github.com/wklee610/gpu-workload-exporter/internal/metadata"
	"github.com/wklee610/gpu-workload-exporter/internal/workload"
)

const version = "0.0.3"

type config struct {
	listen  string
	port    int
	once    bool
	sampler workload.Sampler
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
	f.StringVar(&c.sampler.ProcRoot, "proc", "/proc", "Host procfs path")
	f.StringVar(&c.sampler.PasswdFile, "passwd", "/etc/passwd", "Host passwd file")
	f.StringVar(&c.sampler.DockerSocket, "docker-socket", "", "Unix socket for optional Docker image lookup")
	f.StringVar(&c.sampler.DockerOwnerLabel, "docker-owner-label", metadata.DefaultDockerOwnerLabel, "Docker label reporting the initiator (empty disables lookup)")
	f.BoolVar(&c.sampler.IncludeCommand, "include-command", false, "Expose full unredacted argv in output")
	f.BoolVar(&c.once, "once", false, "Print one JSON snapshot and exit")
	f.BoolVar(&c.sampler.Demo, "demo", false, "Use synthetic data without host or GPU access")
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
	c.sampler.Interval = time.Duration(*interval * float64(time.Second))
	logger := log.New(errOut, "", log.LstdFlags)
	if c.sampler.IncludeCommand {
		logger.Print("Full command lines enabled. Output may contain secrets.")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if c.sampler.Demo {
		logger.Print("Demo mode uses synthetic process data.")
	} else {
		c.sampler.Reader = gpu.NewReader()
		defer c.sampler.Reader.Close()
	}
	initial := c.sampler.Sample(ctx)
	if c.once {
		if err := json.NewEncoder(out).Encode(initial); err != nil {
			logger.Print(err)
			return 1
		}
		if initial.Failed() {
			return 1
		}
		return 0
	}
	if err := serve(ctx, c, initial, logger); err != nil {
		logger.Print(err)
		return 1
	}
	return 0
}
