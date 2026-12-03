package api_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/markusewalker/kubedoctor/internal/api"
)

func TestServe_OnListeningReceivesTheBoundAddressWhenReady(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type result struct {
		addr      net.Addr
		healthErr error
		body      string
	}

	got := make(chan result, 1)
	done := make(chan error, 1)

	onListening := func(addr net.Addr) {
		// By the time the callback runs the server must already answer requests.
		resp, err := http.Get("http://" + addr.String() + "/healthz")
		r := result{addr: addr, healthErr: err}
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			r.body = string(b)
		}
		got <- r
	}

	go func() {
		done <- api.Serve(ctx, "127.0.0.1:0", api.NewHandler(api.Options{ClientFor: noClient}), io.Discard, api.WithOnListening(onListening))
	}()

	select {
	case r := <-got:
		tcp, ok := r.addr.(*net.TCPAddr)
		if !ok || tcp.Port == 0 {
			t.Errorf("callback should get the real bound port, got %v", r.addr)
		}
		if r.healthErr != nil || !strings.Contains(r.body, `"ok"`) {
			t.Errorf("server not ready when the callback ran: %v %q", r.healthErr, r.body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("callback never ran")
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("shutdown: %v", err)
	}
}

func TestServe_SlowCallbackDoesNotBlockTheServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	defer close(release)

	announce := &syncBuffer{}
	done := make(chan error, 1)

	go func() {
		done <- api.Serve(ctx, "127.0.0.1:0", api.NewHandler(api.Options{ClientFor: noClient}), announce,
			api.WithOnListening(func(net.Addr) { <-release })) // launching a browser can be slow
	}()

	var url string
	for i := 0; i < 300 && url == ""; i++ {
		if _, after, ok := strings.Cut(announce.String(), "http://"); ok {
			url = "http://" + strings.TrimSpace(after)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if url == "" {
		t.Fatal("server did not start")
	}

	resp, err := http.Get(url + "/healthz")
	if err != nil {
		t.Fatalf("server blocked behind the callback: %v", err)
	}
	_ = resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve returned an error on shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown blocked behind the callback")
	}
}

func TestServe_NoCallbackWhenListeningFails(t *testing.T) {
	called := make(chan struct{}, 1)

	err := api.Serve(context.Background(), "not-an-address", http.NewServeMux(), io.Discard,
		api.WithOnListening(func(net.Addr) { called <- struct{}{} }))
	if err == nil {
		t.Fatal("expected a listen error")
	}

	select {
	case <-called:
		t.Error("the callback must not run when the server never started")
	case <-time.After(100 * time.Millisecond):
	}
}
