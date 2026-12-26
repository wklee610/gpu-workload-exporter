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
		"passwd":      "tester:x:1001:1001::/home/tester:/bin/sh\n",
		"uptime":      "301.5 0",
		"42/stat":     "42 (strange ) name) S " + strings.Repeat("0 ", 18) + fmt.Sprint(int(10*metadata.ClockTicks())),
		"42/status":   "Name:\tworker\nUid:\t0\t1001\t0\t0\n",
		"42/comm":     "worker\"foo\n",
		"42/cmdline":  "python\x00a b.py\x00--key=test-secret\x00a\"\nb\x00\x00",
		"42/loginuid": "2000\n",
		"42/cgroup":   "0::/system.slice/docker-" + cid + ".scope\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return workload.Sampler{DockerOwnerLabel: metadata.DefaultDockerOwnerLabel, Reader: fakeReader{}, ProcRoot: dir, PasswdFile: filepath.Join(dir, "passwd"), Interval: time.Second}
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
		fmt.Fprintf(w, `[{"Id":"%s","Names":["/job-1"],"Image":"repo/model:v1","ImageID":"sha256:abc","Labels":{"gpu.owner":"bob","team.owner":"김GPU","misc":"never-include-this","invalid":"line\nbreak"},"Command":"never-include-this"}]`, cid)
	})}
	go server.Serve(l)
	defer server.Close()
	s := c.Sample(t.Context())
	if s.Failed() || len(s.Workloads) != 2 || calls.Load() != 1 {
		t.Fatalf("%+v", s)
	}
	w := s.Workloads[0]
	if w.Identity.Username != "tester" || w.Identity.UID != "1001" || *w.Running != 291.5 || *w.Container != (metadata.Container{Name: "job-1", Image: "repo/model:v1", ImageID: "sha256:abc", Owner: "bob"}) {
		t.Fatalf("%+v", w)
	}
	if w.Identity.Command != "python 'a b.py' --key=test-secret 'a\"\nb' ''" {
		t.Error(w.Identity.Command)
	}
	text := scrape(t, metrics.New("test", false, c.IncludeCommand, s).Handler())
	for _, check := range []string{`gpu_workload_processes{gpu="2",uuid="GPU-c"} 0`, `username="tester"`, `initiator="bob"`, `initiator_source="docker_label"`, `loginuid="2000"`, `image="repo/model:v1"`, `process="worker\"foo"`, `command="python`} {
		if !strings.Contains(text, check) {
			t.Error("missing", check)
		}
	}
	if strings.Count(text, "gpu_workload_process_info{") != 2 || strings.Contains(text, "never-include-this") || strings.Contains(text, "gpu_workload_sm_utilization_ratio{") {
		t.Fatal(text)
	}
	for key, want := range map[string]string{"gpu.owner": "bob", "team.owner": "김GPU", "invalid": "", "absent": "", "": ""} {
		c.DockerOwnerLabel = key
		snap := c.Sample(t.Context())
		for _, item := range snap.Workloads {
			id := item.Identity
			if snap.Failed() || id.Username != "tester" || id.Initiator != want || (id.InitiatorSource == "docker_label") != (want != "") {
				t.Errorf("key %q: %+v", key, item)
			}
		}
	}
}

func TestHostLoginUID(t *testing.T) {
	c := fixture(t)
	dir := filepath.Join(c.ProcRoot, "42")
	if err := os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::/user.slice/user-0.slice/session-10.scope\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.PasswdFile, []byte("root:x:0:0::/:/bin/sh\ntester:x:1001:1001::/:/bin/sh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ raw, uid, name, source string }{
		{"0\n", "0", "root", "loginuid"},
		{"1001", "1001", "tester", "loginuid"},
		{"2000", "2000", "2000", "loginuid"},
		{"4294967295\n", "", "", "unknown"},
		{"4294967296", "", "", "unknown"},
		{"-1", "", "", "unknown"},
		{"invalid", "", "", "unknown"},
		{"", "", "", "unknown"},
	} {
		if err := os.WriteFile(filepath.Join(dir, "loginuid"), []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		s := c.Sample(t.Context())
		id := s.Workloads[0].Identity
		if s.Failed() || id.LoginUID != tc.uid || id.Username != "tester" || id.Initiator != tc.name || id.InitiatorSource != tc.source {
			t.Errorf("loginuid %q: %+v, %v", tc.raw, id, s.Errors)
		}
	}
	if err := os.Remove(filepath.Join(dir, "loginuid")); err != nil {
		t.Fatal(err)
	}
	s := c.Sample(t.Context())
	if id := s.Workloads[0].Identity; s.Failed() || id.Initiator != "" || id.InitiatorSource != "unknown" || id.Username != "tester" {
		t.Fatal("missing loginuid should be optional", id)
	}
}

func TestPartialMetadata(t *testing.T) {
	c := fixture(t)
	c.DockerSocket = "missing.sock"
	s := c.Sample(t.Context())
	if s.Workloads[0].Identity.Initiator != "" || s.Workloads[0].Identity.InitiatorSource != "unknown" || len(s.Errors["docker"]) != 1 || len(s.Errors["procfs"]) != 0 {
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
