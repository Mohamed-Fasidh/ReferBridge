package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestResumeScannerProtocol(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		want           error
	}{
		{"clean", "stream: OK\x00", nil},
		{"infected", "stream: Synthetic-Signature FOUND\x00", errResumeRejected},
		{"error", "stream: ERROR\x00", errResumeScanUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			data := bytes.Repeat([]byte("synthetic"), 5000)
			serverResult := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					serverResult <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				var command [10]byte
				if _, err = io.ReadFull(conn, command[:]); err != nil || string(command[:]) != "zINSTREAM\x00" {
					serverResult <- fmt.Errorf("invalid command: %v", err)
					return
				}
				var received bytes.Buffer
				for {
					var h [4]byte
					if _, err = io.ReadFull(conn, h[:]); err != nil {
						serverResult <- err
						return
					}
					n := binary.BigEndian.Uint32(h[:])
					if n == 0 {
						break
					}
					if n > 32*1024 {
						serverResult <- errors.New("chunk too large")
						return
					}
					if _, err = io.CopyN(&received, conn, int64(n)); err != nil {
						serverResult <- err
						return
					}
				}
				if !bytes.Equal(received.Bytes(), data) {
					serverResult <- errors.New("content mismatch")
					return
				}
				_, err = io.WriteString(conn, tc.response)
				serverResult <- err
			}()
			got := scanResumeClamAV(context.Background(), listener.Addr().String(), data)
			if !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			if err = <-serverResult; err != nil {
				t.Fatal(err)
			}
		})
	}
	if err := scanResumeClamAV(context.Background(), "127.0.0.1:1", []byte("synthetic")); !errors.Is(err, errResumeScanUnavailable) {
		t.Fatalf("unavailable scanner returned %v", err)
	}
	if err := scanResumeClamAV(context.Background(), "127.0.0.1:1", nil); !errors.Is(err, errResumeRejected) {
		t.Fatalf("empty file returned %v", err)
	}
}
