//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"inventory-order-api/common/config"
	"inventory-order-api/common/logger"
	"inventory-order-api/internal/testutil"
)

// notifyListener reports when http.Server.Shutdown closes the listener.
type notifyListener struct {
	net.Listener
	once   sync.Once
	closed chan struct{}
}

func (l *notifyListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.closed) })
	return err
}

// syncBuffer lets the server goroutines write logs while the test reads them at the end.
// It also closes listening when the server logs that it is serving, so the test waits on an event, not a timeout.
type syncBuffer struct {
	mu        sync.Mutex
	b         bytes.Buffer
	once      sync.Once
	listening chan struct{}
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes.Contains(p, []byte(`"http server listening"`)) {
		s.once.Do(func() { close(s.listening) })
	}
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestGracefulShutdownDrainsInFlightRequest holds a real /readyz request inside the handler, starts shutdown,
// and checks with channels (no sleeps) that: the listener closes, new connections are refused, the held
// request still completes and still reaches Postgres and Redis, and only then are Redis and Postgres closed.
func TestGracefulShutdownDrainsInFlightRequest(t *testing.T) {
	dsn := os.Getenv("APP_TEST_POSTGRES_DSN")
	if dsn == "" {
		testutil.SkipOrFail(t, "APP_TEST_POSTGRES_DSN not set")
	}
	t.Setenv("APP_POSTGRES_DSN", dsn)
	t.Setenv("APP_REDIS_ADDR", os.Getenv("APP_TEST_REDIS_ADDR"))
	t.Setenv("APP_REDIS_PASSWORD", os.Getenv("APP_TEST_REDIS_PASSWORD"))
	t.Setenv("APP_REDIS_DB", os.Getenv("APP_TEST_REDIS_DB"))
	t.Setenv("APP_JWT_SECRET", "c2h1dGRvd24tdGVzdC1vbmx5LXNlY3JldC0zMi1ieXRlcyE=")
	t.Setenv("APP_HTTP_SHUTDOWN_TIMEOUT", "10s")
	t.Setenv("APP_AUTH_BCRYPT_COST", "10") // startup hashes a dummy password; keep it quick under -race
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{listening: make(chan struct{})}
	log := logger.New(logs, "shutdown-test", cfg.App.Env, "info")

	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := &notifyListener{Listener: raw, closed: make(chan struct{})}
	addr := raw.Addr().String()

	entered, release := make(chan struct{}), make(chan struct{})
	hold := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test-Hold") == "1" {
				close(entered)
				<-release
			}
			next.ServeHTTP(w, r)
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- serveOn(ctx, cfg, log, ln, hold) }()

	select {
	case <-logs.listening:
	case err := <-served:
		t.Fatalf("serveOn exited during startup: %v\n%s", err, logs.String())
	case <-time.After(60 * time.Second):
		t.Fatalf("server did not start\n%s", logs.String())
	}
	client := &http.Client{Timeout: 15 * time.Second}
	if resp, err := client.Get("http://" + addr + "/healthz"); err != nil || resp.StatusCode != 200 {
		var served_ error
		select {
		case served_ = <-served:
		default:
		}
		t.Fatalf("server not up: %v (serveOn: %v)\n%s", err, served_, logs.String())
	} else {
		resp.Body.Close()
	}

	type result struct {
		status int
		body   string
		err    error
	}
	inFlight := make(chan result, 1)
	go func() {
		req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/readyz", nil)
		req.Header.Set("X-Test-Hold", "1")
		resp, err := client.Do(req)
		if err != nil {
			inFlight <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		inFlight <- result{status: resp.StatusCode, body: string(b)}
	}()

	wait := func(ch <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
		}
	}
	wait(entered, "request to enter the handler")
	cancel() // same effect as SIGTERM: run's signal.NotifyContext cancels this context
	wait(ln.closed, "listener close")

	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		t.Fatal("new connection accepted after shutdown started")
	}
	select {
	case err := <-served:
		t.Fatalf("serveOn returned while a request was still in flight: %v", err)
	default:
	}

	close(release)
	res := <-inFlight
	if res.err != nil || res.status != http.StatusOK {
		t.Fatalf("in-flight request: status %d, err %v, body %s", res.status, res.err, res.body)
	}
	var env struct {
		Data map[string]string `json:"data"`
	}
	_ = json.Unmarshal([]byte(res.body), &env)
	if env.Data["postgres"] != "ok" || env.Data["redis"] != "ok" {
		t.Fatalf("Postgres/Redis not usable during shutdown: %s", res.body)
	}

	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serveOn: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serveOn did not return after the request finished")
	}

	out := logs.String()
	order := []string{`"shutdown signal received"`, `"route":"/readyz"`, `"http server stopped"`, `"redis connection closed"`, `"postgres connection closed"`}
	last := -1
	for _, m := range order {
		i := strings.Index(out, m)
		if i <= last {
			t.Fatalf("log %s missing or out of order; want order %v\n%s", m, order, out)
		}
		last = i
	}
}
