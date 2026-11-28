package main

import "unicode/utf8"

// New passwords are measured in Unicode code points; the byte cap bounds hashing work.
func validNewPassword(p string) bool {
	n := utf8.RuneCountInString(p)
	if !utf8.ValidString(p) || n < 12 || n > 128 || len(p) > 512 {
		return false
	}
	var upper, lower, number, special bool
	for _, c := range p {
		upper = upper || (c >= 'A' && c <= 'Z')
		lower = lower || (c >= 'a' && c <= 'z')
		number = number || (c >= '0' && c <= '9')
		special = special || (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
	}
	return upper && lower && number && special
}

// Existing credentials may predate the current minimum.
func validLoginPassword(p string) bool { return utf8.ValidString(p) && len(p) > 0 && len(p) <= 512 }
