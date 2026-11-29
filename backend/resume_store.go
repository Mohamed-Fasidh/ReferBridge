package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// resumeStore objects are immutable; authorization and malware scanning must
// happen before use. This development adapter requires a trusted, private,
// pre-existing directory that is never served as static content.
type resumeStore interface {
	Put([]byte) (string, error)
	Open(string) (io.ReadCloser, error)
	Delete(string) error
}

type localResumeStore struct{ root string }

var resumeObjectKey = regexp.MustCompile(`^[a-f0-9]{64}$`)

func newLocalResumeStore(root string) (*localResumeStore, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("resume directory must be absolute")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("resume directory must be an existing directory")
	}
	return &localResumeStore{root: filepath.Clean(root)}, nil
}

func (s *localResumeStore) Put(data []byte) (string, error) {
	if len(data) == 0 || len(data) > maxResumeBytes {
		return "", errors.New("invalid resume size")
	}
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(nonce[:])
	if err := s.putReserved(key, data); err != nil {
		return "", err
	}
	return key, nil
}

func (s *localResumeStore) putReserved(key string, data []byte) error {
	if !resumeObjectKey.MatchString(key) || len(data) == 0 || len(data) > maxResumeBytes {
		return errors.New("invalid resume object")
	}
	f, err := os.OpenFile(filepath.Join(s.root, key), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.Copy(f, bytes.NewReader(data))
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(filepath.Join(s.root, key))
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	return nil
}

func (s *localResumeStore) Open(key string) (io.ReadCloser, error) {
	if !resumeObjectKey.MatchString(key) {
		return nil, errors.New("invalid resume object key")
	}
	name := filepath.Join(s.root, key)
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("invalid resume object")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		f.Close()
		return nil, errors.New("resume object changed during open")
	}
	return f, nil
}

func (s *localResumeStore) Delete(key string) error {
	if !resumeObjectKey.MatchString(key) {
		return errors.New("invalid resume object key")
	}
	return os.Remove(filepath.Join(s.root, key))
}
