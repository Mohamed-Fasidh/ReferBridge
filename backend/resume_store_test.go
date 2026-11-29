package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalResumeStore(t *testing.T) {
	dir := t.TempDir()
	store, err := newLocalResumeStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = newLocalResumeStore("relative"); err == nil {
		t.Fatal("relative directory accepted")
	}
	if _, err = newLocalResumeStore(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing directory accepted")
	}
	content := []byte("synthetic private document")
	first, err := store.Put(content)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Put(content)
	if err != nil || first == second || !resumeObjectKey.MatchString(first) {
		t.Fatalf("invalid object key: %v", err)
	}
	r, err := store.Open(first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("incorrect object content: %v", err)
	}
	for _, key := range []string{"../escape", filepath.Join(dir, "file"), strings.Repeat("a", 63), strings.Repeat("Z", 64)} {
		if _, err = store.Open(key); err == nil {
			t.Fatal("invalid object key opened")
		}
		if err = store.Delete(key); err == nil {
			t.Fatal("invalid object key deleted")
		}
	}
	if _, err = store.Put(nil); err == nil {
		t.Fatal("empty object stored")
	}
	objectDirectory := strings.Repeat("b", 64)
	if err = os.Mkdir(filepath.Join(dir, objectDirectory), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open(objectDirectory); err == nil {
		t.Fatal("directory accepted as resume")
	}
	if _, err = store.Put(make([]byte, maxResumeBytes+1)); err == nil {
		t.Fatal("oversize object stored")
	}
	if err = store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open(first); err == nil {
		t.Fatal("deleted object opened")
	}
	if r, err = store.Open(second); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
}
