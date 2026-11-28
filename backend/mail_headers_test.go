package main

import "testing"

func TestMailHeaderValidation(t *testing.T) {
	if err := validateMailHeaders("person@example.test", "Verification"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ email, subject string }{
		{"person@example.test\r\nBcc: other@example.test", "Verification"},
		{"person@example.test", "Verify\r\nBcc: other@example.test"},
		{"Person <person@example.test>", "Verification"},
		{"person@example.test", ""},
	} {
		if err := validateMailHeaders(item.email, item.subject); err == nil {
			t.Fatal("invalid mail header accepted")
		}
	}
}
