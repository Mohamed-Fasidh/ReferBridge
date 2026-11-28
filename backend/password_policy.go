package main

import "unicode/utf8"

// New passwords are measured in Unicode code points; the byte cap bounds hashing work.
func validNewPassword(p string) bool {
	n := utf8.RuneCountInString(p)
	return utf8.ValidString(p) && n >= 12 && n <= 128 && len(p) <= 512
}

// Existing credentials may predate the current minimum.
func validLoginPassword(p string) bool { return utf8.ValidString(p) && len(p) > 0 && len(p) <= 512 }
