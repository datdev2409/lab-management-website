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
	response := make(chan int, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			response <- 0
			return
		}
		defer resp.Body.Close()
		response <- resp.StatusCode
	}()

	select {
	case <-requestStarted:
	case status := <-response:
		t.Fatalf("request completed before reaching handler, status %d", status)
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
	if status := <-response; status != http.StatusNoContent {
		t.Fatalf("active request returned status %d, want %d", status, http.StatusNoContent)
	}
	if err := <-serveDone; err != nil {
		t.Fatal(err)
	}
}
