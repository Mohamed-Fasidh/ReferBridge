package main

import "testing"

func TestValidProfessionalLinks(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", true}, {"https://example.org/profile\nhttps://example.com/work", true},
		{"http://example.org", false}, {"javascript:alert(1)", false}, {"https://user:pass@example.org", false},
		{"https://example.org/space here", false}, {"https://", false},
	}
	for _, test := range tests {
		if got := validProfessionalLinks(test.value); got != test.want {
			t.Errorf("validProfessionalLinks(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}
