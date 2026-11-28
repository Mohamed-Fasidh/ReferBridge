package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeUntilShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	server := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
	if err := serveUntilShutdown(ctx, server, time.Second); err != nil {
		t.Fatalf("cancelled server: %v", err)
	}
}
func TestServeUntilShutdownReportsListenFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	server := &http.Server{Addr: listener.Addr().String(), Handler: http.NewServeMux()}
	if err = serveUntilShutdown(ctx, server, time.Second); err == nil {
		t.Fatal("occupied port was accepted")
	}
}
