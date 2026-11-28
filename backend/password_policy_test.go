package main

import (
	"strings"
	"testing"
)

func TestPasswordPolicyUnicodeAndLegacyLogin(t *testing.T) {
	for _, p := range []string{"Aa1!" + strings.Repeat("é", 8), "Aa1!" + strings.Repeat("😀", 124), "ExamplePass1!"} {
		if !validNewPassword(p) || !validLoginPassword(p) {
			t.Fatalf("valid password rejected")
		}
	}
	for _, p := range []string{strings.Repeat("é", 11), strings.Repeat("😀", 129), string([]byte{0xff}), "abcdefghij1!", "ABCDEFGHIJ1!", "Abcdefghijk!", "Abcdefghij12"} {
		if validNewPassword(p) {
			t.Fatal("invalid new password accepted")
		}
	}
	if !validLoginPassword("old-short") || validLoginPassword("") || validLoginPassword(strings.Repeat("a", 513)) {
		t.Fatal("legacy login bounds incorrect")
	}
}
