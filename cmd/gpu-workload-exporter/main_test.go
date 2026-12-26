package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"testing"
	"time"

	"github.com/wklee610/gpu-workload-exporter/internal/workload"
)

func TestCLI(t *testing.T) {
	for _, args := range [][]string{{"--interval", "0"}, {"--interval", "nan"}, {"--interval", "+Inf"}, {"--port", "70000"}, {"extra"}} {
		if run(args, io.Discard, io.Discard) != 2 {
			t.Errorf("accepted %v", args)
		}
	}
	for _, include := range []bool{false, true} {
		out := new(bytes.Buffer)
		args := []string{"--demo", "--once"}
		if include {
			args = append(args, "--include-command")
		}
		if run(args, out, io.Discard) != 0 {
			t.Fatal("demo failed")
		}
		var s workload.Snapshot
		if err := json.Unmarshal(out.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if len(s.Workloads) != 2 || (s.Workloads[0].Identity.Command == "python train.py") != include || s.Workloads[1].Container.Image != "example/inference:v1" {
			t.Fatal(s)
		}
		host, docker := s.Workloads[0].Identity, s.Workloads[1].Identity
		if host.LoginUID != "1000" || host.Initiator != "alice" || host.InitiatorSource != "loginuid" ||
			docker.Username != "root" || docker.Initiator != "bob" || docker.InitiatorSource != "docker_label" {
			t.Fatalf("bad demo attribution: %+v %+v", host, docker)
		}
	}
	out := new(bytes.Buffer)
	if run([]string{"--once", "--proc", t.TempDir()}, out, io.Discard) != 1 || !json.Valid(out.Bytes()) {
		t.Fatal("expected partial JSON and nonzero exit")
	}
}

func TestShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := config{listen: "127.0.0.1", sampler: workload.Sampler{Demo: true, Interval: time.Second}}
	if err := serve(ctx, c, workload.Demo(0, false), log.New(io.Discard, "", 0)); err != nil {
		t.Fatal(err)
	}
}
