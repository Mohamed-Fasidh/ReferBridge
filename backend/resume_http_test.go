package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func syntheticResumeScanner(t *testing.T, response string) (string, <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		defer listener.Close()
		conn, e := listener.Accept()
		if e != nil {
			done <- e
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		var command [10]byte
		if _, e = io.ReadFull(conn, command[:]); e != nil || string(command[:]) != "zINSTREAM\x00" {
			done <- fmt.Errorf("bad scanner command: %v", e)
			return
		}
		for {
			var header [4]byte
			if _, e = io.ReadFull(conn, header[:]); e != nil {
				done <- e
				return
			}
			n := binary.BigEndian.Uint32(header[:])
			if n == 0 {
				break
			}
			if n > 32768 {
				done <- fmt.Errorf("oversized scanner chunk")
				return
			}
			if _, e = io.CopyN(io.Discard, conn, int64(n)); e != nil {
				done <- e
				return
			}
		}
		_, e = io.WriteString(conn, response)
		done <- e
	}()
	return listener.Addr().String(), done
}

func TestLocalResumeUploadDisabledOrUnsafeConfiguration(t *testing.T) {
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "")
	w := httptest.NewRecorder()
	uploadLocalResumeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader("test")), 1)
	if w.Code != 503 {
		t.Fatalf("disabled upload returned %d", w.Code)
	}
	capability := httptest.NewRecorder()
	localResumeCapability(capability, httptest.NewRequest(http.MethodGet, "/api/account/resume/capability", nil), 1)
	if !strings.Contains(capability.Body.String(), `"enabled":false`) {
		t.Fatal("disabled capability reported enabled")
	}
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "true")
	t.Setenv("RESUME_SCANNER_ADDRESS", "8.8.8.8:3310")
	w = httptest.NewRecorder()
	uploadLocalResumeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader("test")), 1)
	if w.Code != 503 {
		t.Fatalf("remote scanner accepted: %d", w.Code)
	}
	w = httptest.NewRecorder()
	routes().ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader("test")))
	if w.Code != 401 {
		t.Fatalf("unauthenticated upload returned %d", w.Code)
	}
}

func TestResumeRequestDeadline(t *testing.T) {
	w := &exportDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	before := time.Now()
	r, cancel, err := resumeRequestDeadline(w, httptest.NewRequest(http.MethodPut, "/api/account/resume", nil))
	defer cancel()
	deadline, ok := r.Context().Deadline()
	if err != nil || !ok || w.deadline != deadline || deadline.Before(before.Add(54*time.Second)) || deadline.After(time.Now().Add(56*time.Second)) {
		t.Fatalf("incorrect bounded résumé deadline: %v", err)
	}
}
