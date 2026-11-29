package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// The bucket must be private, its credentials restricted, and its transport
// and configuration vetted externally before use.
type s3ResumeStore struct {
	client         *s3.Client
	bucket, prefix string
}

// These methods adapt S3 to the existing storage interface.
func (s *s3ResumeStore) Put(data []byte) (string, error) {
	key := random()
	if err := s.putReserved(context.Background(), key, data); err != nil {
		return "", err
	}
	return key, nil
}

func (s *s3ResumeStore) Open(key string) (io.ReadCloser, error) {
	return s.OpenContext(context.Background(), key)
}

func (s *s3ResumeStore) OpenContext(ctx context.Context, key string) (io.ReadCloser, error) {
	data, err := s.read(ctx, key)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *s3ResumeStore) Delete(key string) error {
	return s.delete(context.Background(), key)
}

func (s *s3ResumeStore) DeleteContext(ctx context.Context, key string) error {
	return s.delete(ctx, key)
}

func newS3ResumeStore(client *s3.Client, bucket, prefix string) (*s3ResumeStore, error) {
	if client == nil || strings.TrimSpace(bucket) == "" || strings.ContainsAny(bucket, "/\\ \t\r\n") {
		return nil, errors.New("invalid private bucket")
	}
	if prefix != "" && (strings.HasPrefix(prefix, "/") || strings.Contains(prefix, "..") || strings.ContainsAny(prefix, "\\\r\n")) {
		return nil, errors.New("invalid object prefix")
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return &s3ResumeStore{client: client, bucket: bucket, prefix: prefix}, nil
}

func (s *s3ResumeStore) putReserved(ctx context.Context, key string, data []byte) error {
	if !resumeObjectKey.MatchString(key) || len(data) == 0 || len(data) > maxResumeBytes {
		return errors.New("invalid resume object")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(s.prefix + key), Body: bytes.NewReader(data), ContentType: aws.String("application/octet-stream"), IfNoneMatch: aws.String("*")})
	return err
}

func (s *s3ResumeStore) read(ctx context.Context, key string) ([]byte, error) {
	if !resumeObjectKey.MatchString(key) {
		return nil, errors.New("invalid resume object key")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(s.prefix + key)})
	if err != nil {
		return nil, err
	}
	defer out.Body.Close()
	data, err := io.ReadAll(io.LimitReader(out.Body, maxResumeBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResumeBytes {
		return nil, errors.New("stored resume exceeds limit")
	}
	return data, nil
}

func (s *s3ResumeStore) delete(ctx context.Context, key string) error {
	if !resumeObjectKey.MatchString(key) {
		return errors.New("invalid resume object key")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(s.prefix + key)})
	return err
}
