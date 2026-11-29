package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3ResumeStoreSynthetic(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.URL.Path, "/private-bucket/resumes/") || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "bad request", 400)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" {
				http.Error(w, "missing precondition", 400)
				return
			}
			if _, exists := objects[r.URL.Path]; exists {
				w.WriteHeader(412)
				return
			}
			data, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			objects[r.URL.Path] = data
			w.WriteHeader(200)
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				return
			}
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(204)
		default:
			w.WriteHeader(405)
		}
	}))
	defer server.Close()
	client := s3.New(s3.Options{Region: "us-east-1", BaseEndpoint: aws.String(server.URL), UsePathStyle: true, HTTPClient: server.Client(), RetryMaxAttempts: 1, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "synthetic", SecretAccessKey: "synthetic-secret"}, nil
	})})
	store, err := newS3ResumeStore(client, "private-bucket", "resumes")
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	content := []byte("synthetic private object")
	if err = store.putReserved(context.Background(), key, content); err != nil {
		t.Fatal(err)
	}
	if err = store.putReserved(context.Background(), key, content); err == nil {
		t.Fatal("overwrite accepted")
	}
	got, err := store.read(context.Background(), key)
	if err != nil || string(got) != string(content) {
		t.Fatalf("read failed: %v", err)
	}
	if err = store.delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if _, err = store.read(context.Background(), key); err == nil {
		t.Fatal("deleted object read")
	}
	var shared resumeStore = store
	sharedKey, err := shared.Put(content)
	if err != nil {
		t.Fatal(err)
	}
	r, err := shared.Open(sharedKey)
	if err != nil {
		t.Fatal(err)
	}
	sharedContent, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || string(sharedContent) != string(content) {
		t.Fatalf("shared store read: %v", err)
	}
	if err = shared.Delete(sharedKey); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	objects["/private-bucket/resumes/"+key] = make([]byte, maxResumeBytes+1)
	mu.Unlock()
	if _, err = store.read(context.Background(), key); err == nil {
		t.Fatal("oversized stored object accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = store.putReserved(cancelled, strings.Repeat("c", 64), content); err == nil {
		t.Fatal("cancelled object upload succeeded")
	}
	if err = store.DeleteContext(cancelled, key); err == nil {
		t.Fatal("cancelled object deletion succeeded")
	}
	if r, err = store.OpenContext(cancelled, key); err == nil {
		_ = r.Close()
		t.Fatal("cancelled object read succeeded")
	}
	if err = store.delete(context.Background(), "../outside"); err == nil {
		t.Fatal("invalid key accepted")
	}
	if _, err = newS3ResumeStore(client, "private-bucket", "../outside"); err == nil {
		t.Fatal("invalid prefix accepted")
	}
}
