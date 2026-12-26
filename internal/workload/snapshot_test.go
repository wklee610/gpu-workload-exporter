package workload_test

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wklee610/gpu-workload-exporter/internal/gpu"
	"github.com/wklee610/gpu-workload-exporter/internal/metadata"
	"github.com/wklee610/gpu-workload-exporter/internal/metrics"
	"github.com/wklee610/gpu-workload-exporter/internal/workload"
)

var cid = strings.Repeat("af", 32)

type fakeReader struct{}

func (fakeReader) Close() {}
func (fakeReader) Read(uint64) ([]gpu.Device, []string) {
	p := gpu.Process{PID: 42, Context: "compute", Memory: new(uint64(1 << 30))}
	return []gpu.Device{
		{Index: 0, UUID: "GPU-a", Processes: []gpu.Process{p}},
		{Index: 1, UUID: "GPU-b", Processes: []gpu.Process{p}},
		{Index: 2, UUID: "GPU-c"},
	}, nil
}

func fixture(t *testing.T) workload.Sampler {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "42"), 0700); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		"passwd":     "tester:x:1001:1001::/home/tester:/bin/sh\n",
		"uptime":     "301.5 0",
		"42/stat":    "42 (strange ) name) S " + strings.Repeat("0 ", 18) + fmt.Sprint(int(10*metadata.ClockTicks())),
		"42/status":  "Name:\tworker\nUid:\t0\t1001\t0\t0\n",
		"42/comm":    "worker\"foo\n",
		"42/cmdline": "python\x00a b.py\x00--key=test-secret\x00a\"\nb\x00\x00",
		"42/cgroup":  "0::/system.slice/docker-" + cid + ".scope\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return workload.Sampler{Reader: fakeReader{}, ProcRoot: dir, PasswdFile: filepath.Join(dir, "passwd"), Interval: time.Second}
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
	c.IncludeCommand = true
	t.Chdir(c.ProcRoot)
	c.DockerSocket = "test.sock"
	l, err := net.Listen("unix", c.DockerSocket)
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
	s := c.Sample(t.Context())
	if s.Failed() || len(s.Workloads) != 2 || calls.Load() != 1 {
		t.Fatalf("%+v", s)
	}
	w := s.Workloads[0]
	if w.Identity.Username != "tester" || w.Identity.UID != "1001" || *w.Running != 291.5 || *w.Container != (metadata.Container{Name: "job-1", Image: "repo/model:v1", ImageID: "sha256:abc"}) {
		t.Fatalf("%+v", w)
	}
	if w.Identity.Command != "python 'a b.py' --key=test-secret 'a\"\nb' ''" {
		t.Error(w.Identity.Command)
	}
	text := scrape(t, metrics.New("test", false, c.IncludeCommand, s).Handler())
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
	c.DockerSocket = "missing.sock"
	s := c.Sample(t.Context())
	if len(s.Errors["docker"]) != 1 || len(s.Errors["procfs"]) != 0 {
		t.Fatal(s.Errors)
	}
	text := scrape(t, metrics.New("test", false, c.IncludeCommand, s).Handler())
	if !strings.Contains(text, cid) || strings.Contains(text, "test-secret") || strings.Contains(text, "command=") {
		t.Fatal(text)
	}
	c.DockerSocket = ""
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(filepath.Join(c.ProcRoot, path)); err != nil {
			t.Fatal(err)
		}
	}
	remove("42/cmdline")
	if c.Sample(t.Context()).Failed() {
		t.Error("cmdline accessed without opt-in")
	}
	c.IncludeCommand = true
	if !c.Sample(t.Context()).Failed() {
		t.Error("missing cmdline masked")
	}
	remove("passwd")
	remove("uptime")
	s = c.Sample(t.Context())
	if s.Workloads[0].Identity.Username != "1001" || s.Workloads[0].Running != nil {
		t.Fatal(s)
	}
	remove("42/stat")
	s = c.Sample(t.Context())
	if !s.Failed() || s.Workloads[0].Identity != (metadata.Identity{}) || *s.Workloads[0].Process.Memory != 1<<30 {
		t.Fatal(s)
	}
}
