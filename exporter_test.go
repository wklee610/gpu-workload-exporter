package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var cid = strings.Repeat("af", 32)

func TestDockerCgroups(t *testing.T) {
	for input, want := range map[string]string{
		"0::/system.slice/docker-" + cid + ".scope\n":             cid,
		"1:cpu:/docker/" + cid + "/tasks\n":                       cid,
		"0::/user.slice/user-1000.slice/docker-" + cid + ".scope": cid,
		"0::/other/" + cid + "\n":                                 "",
		"1:cpu:/docker/not-an-id":                                 "",
		"0::/docker/" + cid + "a":                                 "",
	} {
		if got := dockerID(input); got != want {
			t.Fatalf("%q: %q", input, got)
		}
	}
}

type fakeReader struct{}

func (fakeReader) close() {}
func (fakeReader) read(uint64) ([]device, []string) {
	p := process{PID: 42, Context: "compute", Memory: new(uint64(1 << 30))}
	return []device{{0, "GPU-a", []process{p}}, {1, "GPU-b", []process{p}}, {2, "GPU-c", nil}}, nil
}

func fixture(t *testing.T) config {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "42"), 0700); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		"passwd":     "tester:x:1001:1001::/home/tester:/bin/sh\n",
		"uptime":     "301.5 0",
		"42/stat":    "42 (strange ) name) S " + strings.Repeat("0 ", 18) + fmt.Sprint(int(10*clockTicks())),
		"42/status":  "Name:\tworker\nUid:\t0\t1001\t0\t0\n",
		"42/comm":    "worker\"foo\n",
		"42/cmdline": "python\x00a b.py\x00--key=test-secret\x00a\"\nb\x00\x00",
		"42/cgroup":  "0::/system.slice/docker-" + cid + ".scope\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return config{proc: dir, passwd: filepath.Join(dir, "passwd"), interval: time.Second}
}

func scrape(t *testing.T, h http.Handler) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 {
		t.Errorf("HTTP %d: %s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestMultiGPUAndDockerSocket(t *testing.T) {
	c := fixture(t)
	c.command = true
	t.Chdir(c.proc)
	c.socket = "test.sock"
	l, err := net.Listen("unix", c.socket)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.RequestURI() != "/containers/json" {
			t.Error("unexpected Docker API call")
		}
		fmt.Fprintf(w, `[{"Id":"%s","Names":["/job-1"],"Image":"repo/model:v1","ImageID":"sha256:abc","Command":"never-include-this"}]`, cid)
	})}
	go server.Serve(l)
	defer server.Close()
	s := c.sample(t.Context(), fakeReader{})
	if s.failed() || len(s.Workloads) != 2 || calls.Load() != 1 {
		t.Fatalf("%+v", s)
	}
	w := s.Workloads[0]
	if w.Identity.Username != "tester" || w.Identity.UID != "1001" || *w.Running != 291.5 || *w.Container != (container{"job-1", "repo/model:v1", "sha256:abc"}) {
		t.Fatalf("%+v", w)
	}
	if w.Identity.Command != "python 'a b.py' --key=test-secret 'a\"\nb' ''" {
		t.Error(w.Identity.Command)
	}
	text := scrape(t, handler(newCollector(c, s)))
	for _, check := range []string{`gpu_workload_processes{gpu="2",uuid="GPU-c"} 0`, `username="tester"`, `image="repo/model:v1"`, `process="worker\"foo"`, `command="python`} {
		if !strings.Contains(text, check) {
			t.Error("missing", check)
		}
	}
	if strings.Count(text, "gpu_workload_process_info{") != 2 || strings.Contains(text, "never-include-this") || strings.Contains(text, "gpu_workload_sm_utilization_ratio{") {
		t.Fatal(text)
	}
}

func TestPartialMetadata(t *testing.T) {
	c := fixture(t)
	c.socket = "missing.sock"
	s := c.sample(t.Context(), fakeReader{})
	if len(s.Errors["docker"]) != 1 || len(s.Errors["procfs"]) != 0 {
		t.Fatal(s.Errors)
	}
	text := scrape(t, handler(newCollector(c, s)))
	if !strings.Contains(text, cid) || strings.Contains(text, "test-secret") || strings.Contains(text, "command=") {
		t.Fatal(text)
	}
	c.socket = ""
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(filepath.Join(c.proc, path)); err != nil {
			t.Fatal(err)
		}
	}
	remove("42/cmdline")
	if c.sample(t.Context(), fakeReader{}).failed() {
		t.Error("cmdline accessed without opt-in")
	}
	c.command = true
	if !c.sample(t.Context(), fakeReader{}).failed() {
		t.Error("missing cmdline masked")
	}
	remove("passwd")
	remove("uptime")
	s = c.sample(t.Context(), fakeReader{})
	if s.Workloads[0].Identity.Username != "1001" || s.Workloads[0].Running != nil {
		t.Fatal(s)
	}
	remove("42/stat")
	s = c.sample(t.Context(), fakeReader{})
	if !s.failed() || s.Workloads[0].Identity != (identity{}) || *s.Workloads[0].Process.Memory != 1<<30 {
		t.Fatal(s)
	}
}

func TestReusedPID(t *testing.T) {
	c := fixture(t)
	calls := 0
	read := func(p string) ([]byte, error) {
		if filepath.Base(p) == "stat" {
			calls++
			if calls == 2 {
				return []byte("42 (new) S " + strings.Repeat("0 ", 18) + "11"), nil
			}
		}
		return os.ReadFile(p)
	}
	id, ok := readIdentity(read, filepath.Join(c.proc, "42"), nil, true)
	if ok || id != (identity{}) {
		t.Fatal("attributed a reused PID")
	}
}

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
		var s snapshot
		if err := json.Unmarshal(out.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if len(s.Workloads) != 2 || (s.Workloads[0].Identity.Command == "python train.py") != include || s.Workloads[1].Container.Image != "example/inference:v1" {
			t.Fatal(s)
		}
	}
	out := new(bytes.Buffer)
	if run([]string{"--once", "--proc", t.TempDir()}, out, io.Discard) != 1 || !json.Valid(out.Bytes()) {
		t.Fatal("expected partial JSON and nonzero exit")
	}
}

func TestConcurrentScrapesAndStalePIDs(t *testing.T) {
	full := demo(10, true)
	empty := &snapshot{Timestamp: 20, Errors: map[string][]string{"nvml": {"missing driver"}}}
	col := newCollector(config{demo: true}, full)
	h := handler(col)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 10 {
				text := scrape(t, h)
				n := strings.Count(text, "gpu_workload_process_info{")
				if strings.Contains(text, "command=") || (n != 0 && n != 2) || (n == 0) != strings.Contains(text, `collector="nvml"} 0`) {
					t.Error("inconsistent snapshot")
				}
			}
		})
	}
	for range 50 {
		col.current.Store(empty)
		col.current.Store(full)
	}
	wg.Wait()
	col.current.Store(empty)
	if text := scrape(t, h); strings.Contains(text, "pid=") || strings.Contains(text, "gpu_workload_processes{") {
		t.Fatal("stale series")
	}
}

func TestShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := config{listen: "127.0.0.1", demo: true, interval: time.Second}
	if err := serve(ctx, c, nil, demo(0, false), log.New(io.Discard, "", 0)); err != nil {
		t.Fatal(err)
	}
}
