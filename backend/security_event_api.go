package main

import "net/http"

// Users may inspect only their own recent authentication-security events.
func listSecurityEvents(w http.ResponseWriter, r *http.Request, u int64) {
	rows(w, "SELECT id,event,created_at FROM auth_security_events WHERE user_id=$1 ORDER BY id DESC LIMIT 100", u)
}
