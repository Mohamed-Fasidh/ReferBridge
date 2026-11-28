package main

import (
	"bytes"
	"testing"
)

func TestQueueEncryptionAndTampering(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	encrypted, err := seal(key, "012345")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("012345")) {
		t.Fatal("plaintext in encrypted message")
	}
	plain, err := unseal(key, encrypted)
	if err != nil || plain != "012345" {
		t.Fatal("round trip failed")
	}
	encrypted[len(encrypted)-1] ^= 1
	if _, err := unseal(key, encrypted); err == nil {
		t.Fatal("tampering accepted")
	}
}
func TestVerificationMACAndEmail(t *testing.T) {
	key := bytes.Repeat([]byte{2}, 32)
	if otpMAC(key, "a@example.com", "000001") == otpMAC(key, "b@example.com", "000001") {
		t.Fatal("MAC is not bound to email")
	}
	if otpMAC(key, "a@example.com", "000001") == otpMAC(key, "a@example.com", "000002") {
		t.Fatal("MAC is not bound to code")
	}
	email, ok := validEmail("  A@EXAMPLE.COM  ")
	if !ok || email != "a@example.com" {
		t.Fatal("email normalization failed")
	}
	if _, ok := validEmail("bad address"); ok {
		t.Fatal("invalid address accepted")
	}
}
