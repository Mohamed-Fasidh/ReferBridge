package main

import (
	"strings"
	"testing"
)

func TestPasswordPolicyUnicodeAndLegacyLogin(t *testing.T) {
	for _, p := range []string{strings.Repeat("é", 12), strings.Repeat("😀", 128), strings.Repeat("a", 12)} {
		if !validNewPassword(p) || !validLoginPassword(p) {
			t.Fatalf("valid password rejected")
		}
	}
	for _, p := range []string{strings.Repeat("é", 11), strings.Repeat("😀", 129), string([]byte{0xff})} {
		if validNewPassword(p) {
			t.Fatal("invalid new password accepted")
		}
	}
	if !validLoginPassword("old-short") || validLoginPassword("") || validLoginPassword(strings.Repeat("a", 513)) {
		t.Fatal("legacy login bounds incorrect")
	}
}
