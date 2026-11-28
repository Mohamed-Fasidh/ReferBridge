package main

import (
	"testing"
	"time"
)

func TestTOTPAuthenticatorCompatibility(t *testing.T) {
	// RFC 6238's SHA-1 test secret at 59 seconds has a six-digit value of 287082.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	when := time.Unix(59, 0)
	value, ok := totpValue(secret, 1)
	if !ok || value != "287082" {
		t.Fatalf("unexpected TOTP value %q", value)
	}
	if counter, ok := validTOTP(secret, "287082", when, -1); !ok || counter != 1 {
		t.Fatal("valid authenticator code rejected")
	}
	if _, ok := validTOTP(secret, "287082", when, 1); ok {
		t.Fatal("replayed authenticator code accepted")
	}
	if _, ok := validTOTP(secret, "not-a-code", when, -1); ok {
		t.Fatal("invalid authenticator code accepted")
	}
}

func TestMFASetupDefaultsOff(t *testing.T) {
	t.Setenv("ENABLE_TOTP_MFA", "")
	if mfaSetupAvailable() {
		t.Fatal("MFA setup was enabled by default")
	}
	t.Setenv("ENABLE_TOTP_MFA", "true")
	if !mfaSetupAvailable() {
		t.Fatal("MFA setup switch was ignored")
	}
}
