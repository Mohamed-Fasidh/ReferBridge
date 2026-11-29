package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"time"
)

const resumeDownloadLifetime = 5 * time.Minute

// Tokens are not an authorization substitute: callers must authenticate the
// same owner and compare the object key with current metadata on every use.
func issueResumeDownloadToken(secret []byte, owner int64, objectKey string, now time.Time) (string, error) {
	if len(secret) < 32 || owner <= 0 || !resumeObjectKey.MatchString(objectKey) {
		return "", errors.New("invalid download token inputs")
	}
	key, err := hex.DecodeString(objectKey)
	if err != nil {
		return "", err
	}
	payload := make([]byte, 48)
	binary.BigEndian.PutUint64(payload[:8], uint64(owner))
	binary.BigEndian.PutUint64(payload[8:16], uint64(now.Add(resumeDownloadLifetime).Unix()))
	copy(payload[16:], key)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("referbridge-resume-download-v1\x00"))
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(append(payload, mac.Sum(nil)...)), nil
}

func verifyResumeDownloadToken(secret []byte, token string, owner int64, objectKey string, now time.Time) bool {
	if len(secret) < 32 || owner <= 0 || !resumeObjectKey.MatchString(objectKey) || len(token) > 120 {
		return false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 80 {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("referbridge-resume-download-v1\x00"))
	mac.Write(raw[:48])
	if !hmac.Equal(raw[48:], mac.Sum(nil)) {
		return false
	}
	if binary.BigEndian.Uint64(raw[:8]) != uint64(owner) {
		return false
	}
	expiry := binary.BigEndian.Uint64(raw[8:16])
	current := now.Unix()
	if current < 0 || expiry <= uint64(current) || expiry > uint64(current)+uint64(resumeDownloadLifetime/time.Second) {
		return false
	}
	key, err := hex.DecodeString(objectKey)
	return err == nil && subtle.ConstantTimeCompare(raw[16:48], key) == 1
}
