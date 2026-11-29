package main

import (
	"context"
	"errors"
)

// resumeService is not exposed by the HTTP server. Its caller must authorize
// the owner and atomically associate the returned object with their account.
// A future endpoint must not enable this without private storage, cleanup and
// verified scanner configuration.
type resumeService struct {
	store resumeStore
	scan  func(context.Context, []byte) error
}

func (s resumeService) save(ctx context.Context, data []byte) (string, string, error) {
	if s.store == nil || s.scan == nil {
		return "", "", errors.New("resume storage or scanner unavailable")
	}
	mediaType, err := validateResume(data)
	if err != nil {
		return "", "", err
	}
	if err = s.scan(ctx, data); err != nil {
		return "", "", err
	}
	if err = ctx.Err(); err != nil {
		return "", "", err
	}
	key, err := s.store.Put(data)
	if err != nil {
		return "", "", err
	}
	return key, mediaType, nil
}
