//go:build linux && forms_drop

package dropsupervisor

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMutationDoesNotTriggerPerRequestSyncfs(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session=fixture")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, "committed")
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	t.Setenv("CREW_DROP_BACKEND_ADDR", u.Host)
	s := testService(t)
	s.data("ready", nil)

	var flushes atomic.Int32
	s.disk = &volumeBarrier{flush: func() error {
		flushes.Add(1)
		return errors.New("unexpected per-request syncfs")
	}}

	guest := httptest.NewServer(http.HandlerFunc(s.public))
	defer guest.Close()

	resp, err := http.Post(guest.URL+"/api/forms/write", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated || string(body) != "committed" || resp.Header.Get("Set-Cookie") == "" {
		t.Fatalf("unexpected reply: status=%d body=%q cookie=%q", resp.StatusCode, string(body), resp.Header.Get("Set-Cookie"))
	}
	if got := flushes.Load(); got != 0 {
		t.Fatalf("expected 0 per-request syncfs flushes, got %d", got)
	}
}

func TestProxyErrorSetsNoStore(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	proxyError(w, r, errors.New("connection refused"))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadGateway)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want %q", got, "no-store")
	}

	// Verify canceled client context writes nothing.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	wCanceled := httptest.NewRecorder()
	proxyError(wCanceled, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(canceledCtx), errors.New("canceled"))
	if wCanceled.Body.Len() != 0 {
		t.Fatalf("expected empty body for canceled request, got %q", wCanceled.Body.String())
	}

	// Verify private /control/ and /hooks/ paths return 404 with Cache-Control: no-store on the public listener.
	s := testService(t)
	s.data("ready", nil)
	for _, path := range []string{"/control/backup", "/hooks/suspend"} {
		rec := httptest.NewRecorder()
		s.public(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s: Cache-Control = %q, want %q", path, got, "no-store")
		}
	}
}

func TestCanceledDiskWaitNeverCompletesAsSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	gate := make(chan struct{})
	start := make(chan struct{})
	b := &volumeBarrier{flush: func() error { close(start); <-gate; return nil }}
	result := make(chan error, 1)
	go func() { result <- b.wait(ctx) }()
	<-start
	cancel()
	if err := <-result; err != context.Canceled {
		t.Fatal(err)
	}
	close(gate)
}
