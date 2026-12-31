package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeDrainsActiveRequestOnShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	requestStarted := make(chan struct{})
	finishRequest := make(chan struct{})
	shutdownStarted := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		select {
		case <-finishRequest:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	})}
	defer server.Close()
	server.RegisterOnShutdown(func() { close(shutdownStarted) })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	serveDone := make(chan error, 1)
	go func() { serveDone <- serve(ctx, server, listener) }()

	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	type requestResult struct {
		status int
		err    error
	}
	response := make(chan requestResult, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			response <- requestResult{err: err}
			return
		}
		defer resp.Body.Close()
		response <- requestResult{status: resp.StatusCode}
	}()

	select {
	case <-requestStarted:
	case result := <-response:
		t.Fatalf("request completed before reaching handler, status %d, error %v", result.status, result.err)
	}
	cancel()
	select {
	case <-shutdownStarted:
	case err := <-serveDone:
		t.Fatalf("serve returned without starting shutdown: %v", err)
	case <-time.After(time.Second):
		t.Fatal("server did not start shutdown")
	}
	select {
	case err := <-serveDone:
		t.Fatalf("serve returned before the active request finished: %v", err)
	default:
	}
	close(finishRequest)
	result := <-response
	if result.err != nil {
		t.Fatalf("active request failed during shutdown: %v", result.err)
	}
	if result.status != http.StatusNoContent {
		t.Fatalf("active request returned status %d, want %d", result.status, http.StatusNoContent)
	}
	if err := <-serveDone; err != nil {
		t.Fatal(err)
	}
}
