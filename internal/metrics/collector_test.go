package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/wklee610/gpu-workload-exporter/internal/workload"
)

func scrape(t *testing.T, h http.Handler) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 {
		t.Errorf("HTTP %d: %s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestConcurrentScrapesAndStalePIDs(t *testing.T) {
	full := workload.Demo(10, true)
	empty := &workload.Snapshot{Timestamp: 20, Errors: map[string][]string{"nvml": {"missing driver"}}}
	col := New("test", true, false, full)
	h := col.Handler()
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
		col.Update(empty)
		col.Update(full)
	}
	wg.Wait()
	col.Update(empty)
	if text := scrape(t, h); strings.Contains(text, "pid=") || strings.Contains(text, "gpu_workload_processes{") {
		t.Fatal("stale series")
	}
}
