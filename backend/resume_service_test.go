package main

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
)

type resumeTestStore struct{ puts int }

type failingResumeDeleteStore struct{ resumeStore }

type retryResumeDeleteStore struct {
	resumeStore
	calls atomic.Int32
}

func (s *retryResumeDeleteStore) Delete(key string) error {
	if s.calls.Add(1) == 1 {
		return errors.New("synthetic temporary failure")
	}
	return s.resumeStore.Delete(key)
}

type heldResumeDeleteStore struct {
	resumeStore
	started chan struct{}
	release chan struct{}
}

func (s *heldResumeDeleteStore) Delete(key string) error {
	close(s.started)
	<-s.release
	return s.resumeStore.Delete(key)
}

func (s *failingResumeDeleteStore) Delete(string) error {
	return errors.New("synthetic storage failure")
}

func (s *resumeTestStore) Put([]byte) (string, error)         { s.puts++; return "synthetic-key", nil }
func (s *resumeTestStore) Open(string) (io.ReadCloser, error) { return nil, errors.New("unused") }
func (s *resumeTestStore) Delete(string) error                { return nil }

func TestResumeSaveFailsClosed(t *testing.T) {
	store := &resumeTestStore{}
	good := []byte("%PDF-1.7\nsynthetic\n%%EOF\n")
	calls := 0
	svc := resumeService{store: store, scan: func(context.Context, []byte) error { calls++; return errResumeScanUnavailable }}
	if _, _, err := svc.save(context.Background(), []byte("invalid")); err == nil || calls != 0 || store.puts != 0 {
		t.Fatal("invalid file reached scanner or storage")
	}
	if _, _, err := svc.save(context.Background(), good); !errors.Is(err, errResumeScanUnavailable) || store.puts != 0 {
		t.Fatal("unavailable scan reached storage")
	}
	svc.scan = func(context.Context, []byte) error { return errResumeRejected }
	if _, _, err := svc.save(context.Background(), good); !errors.Is(err, errResumeRejected) || store.puts != 0 {
		t.Fatal("rejected file reached storage")
	}
	svc.scan = func(context.Context, []byte) error { return nil }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := svc.save(ctx, good); !errors.Is(err, context.Canceled) || store.puts != 0 {
		t.Fatal("cancelled request reached storage")
	}
	key, kind, err := svc.save(context.Background(), good)
	if err != nil || key != "synthetic-key" || kind != "application/pdf" || store.puts != 1 {
		t.Fatalf("clean file not stored: %v", err)
	}
	if _, _, err = (resumeService{}).save(context.Background(), good); err == nil {
		t.Fatal("missing dependencies accepted")
	}
}
