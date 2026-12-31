package converter

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"
)

func TestMergeExternalSubscriptionLinksDoesNotLeakGoroutines(t *testing.T) {
	t.Setenv("THREE_M_UI_ALLOW_PRIVATE", "1")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/yaml")
		_, _ = w.Write([]byte("proxies:\n  - name: ext-1\n    type: ss\n    server: 1.2.3.4\n    port: 8388\n    cipher: aes-256-gcm\n    password: x\n"))
	}))
	defer srv.Close()

	// Warm up one call so baseline includes any one-time pool goroutines.
	got, _ := mergeExternalSubscriptionLinks(srv.URL, nil, nil)
	if len(got) != 1 {
		t.Fatalf("warmup expected 1 proxy, got %d", len(got))
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	before := runtime.NumGoroutine()

	const iterations = 30
	for i := 0; i < iterations; i++ {
		proxies, _ := mergeExternalSubscriptionLinks(srv.URL, nil, nil)
		if len(proxies) != 1 {
			t.Fatalf("iter %d expected 1 proxy, got %d", i, len(proxies))
		}
	}

	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	after := runtime.NumGoroutine()
	delta := after - before
	t.Logf("goroutines before=%d after=%d delta=%d across %d calls", before, after, delta, iterations)
	if delta > 10 {
		t.Fatalf("goroutine leak detected: before=%d after=%d delta=%d across %d calls", before, after, delta, iterations)
	}
}
