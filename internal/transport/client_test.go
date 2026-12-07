package transport

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestDoBoundsResponseSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("a"), 128))
	}))
	defer srv.Close()

	c := New(srv.Client(), "smskit-test")
	c.MaxResponseSize = 64

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	status, body, err := c.Do(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "response exceeds 64 bytes") {
		t.Fatalf("status=%d body=%d err=%v, want response exceeds 64 bytes", status, len(body), err)
	}
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
}

func TestDoAllowsExactLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("b"), 64))
	}))
	defer srv.Close()

	c := New(srv.Client(), "")
	c.MaxResponseSize = 64

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	status, body, err := c.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if status != http.StatusOK || len(body) != 64 {
		t.Fatalf("status=%d len=%d, want 200 and 64", status, len(body))
	}
}

func TestDoNilRequest(t *testing.T) {
	c := New(nil, "")
	if _, _, err := c.Do(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil request")
	}
}

func TestDoContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(srv.Client(), "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = c.Do(ctx, req)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestDoUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
	}))
	defer srv.Close()

	c := New(srv.Client(), "default-ua")

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	if _, _, err := c.Do(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if gotUA != "default-ua" {
		t.Errorf("got User-Agent %q, want %q", gotUA, "default-ua")
	}

	req2, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req2.Header.Set("User-Agent", "custom-ua")
	if _, _, err := c.Do(context.Background(), req2); err != nil {
		t.Fatal(err)
	}
	if gotUA != "custom-ua" {
		t.Errorf("got User-Agent %q, want %q", gotUA, "custom-ua")
	}
}

func TestDoConcurrent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := New(srv.Client(), "smskit-test")
	const workers = 50
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
			if err != nil {
				errs <- err
				return
			}
			status, body, err := c.Do(context.Background(), req)
			if err != nil {
				errs <- err
				return
			}
			if status != http.StatusOK || string(body) != "ok" {
				errs <- errors.New("unexpected response")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
