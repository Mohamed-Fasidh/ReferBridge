package main

import (
	"net/http"
	"net/url"
	"strings"
)

func admin(f func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		var role string
		if db.QueryRow("SELECT role FROM users WHERE id=$1", u).Scan(&role) != nil || role != "admin" {
			fail(w, 403, "Administrator required")
			return
		}
		f(w, r, u)
	})
}
func professional(m *http.ServeMux) {
	verificationRoutes(m)
	networkingRoutes(m)
	m.HandleFunc("GET /api/admin/email-queue-stats", admin(emailQueueStats))
	m.HandleFunc("GET /api/admin/job-alert-stats", admin(jobAlertStats))
	m.HandleFunc("GET /api/profile", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, "SELECT email,display_name,skills,bio,role,profile_visibility,work_experience,education,professional_links FROM users WHERE id=$1", u)
	}))
	m.HandleFunc("PATCH /api/profile", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		b := body(w, r)
		if !valid(b["display_name"]) || len(b["skills"]) > 4000 || len(b["bio"]) > 4000 || !enumValue(b["profile_visibility"], "private", "members", "connections") {
			fail(w, 400, "Invalid profile")
			return
		}
		var experience, education, links any
		if v, ok := b["work_experience"]; ok {
			if len(v) > 4000 {
				fail(w, 400, "Work experience is too long")
				return
			}
			experience = v
		}
		if v, ok := b["education"]; ok {
			if len(v) > 4000 {
				fail(w, 400, "Education is too long")
				return
			}
			education = v
		}
		if v, ok := b["professional_links"]; ok {
			if !validProfessionalLinks(v) {
				fail(w, 400, "Enter up to ten valid HTTPS links, one per line")
				return
			}
			links = v
		}
		change(w, "UPDATE users SET display_name=$1,skills=$2,bio=$3,profile_visibility=COALESCE(NULLIF($4,''),profile_visibility),work_experience=COALESCE($5::text,work_experience),education=COALESCE($6::text,education),professional_links=COALESCE($7::text,professional_links) WHERE id=$8", b["display_name"], b["skills"], b["bio"], b["profile_visibility"], experience, education, links, u)
	}))
	m.HandleFunc("GET /api/activity", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, "SELECT message,created_at FROM activity WHERE user_id=$1 ORDER BY id DESC LIMIT 100", u)
	}))
	m.HandleFunc("POST /api/reports", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		b := body(w, r)
		if !valid(b["reason"]) {
			fail(w, 400, "Reason required")
			return
		}
		change(w, "INSERT INTO reports(user_id,job_id,reason,title_snapshot,company_snapshot) SELECT $1,id,$3,title,company FROM jobs WHERE id=$2", u, number(b["job_id"]), b["reason"])
	}))
	m.HandleFunc("GET /api/admin/reports", admin(listReports))
	m.HandleFunc("PATCH /api/admin/reports/{id}", admin(func(w http.ResponseWriter, r *http.Request, u int64) {
		resolveReport(w, r, u)
	}))
	m.HandleFunc("POST /api/admin/reports/{id}/view", admin(viewReport))
	m.HandleFunc("GET /api/messages/{id}", protected(readReferralMessages))
	m.HandleFunc("GET /api/messages/unread-counts", protected(referralUnreadCounts))
	m.HandleFunc("POST /api/messages/{id}", protected(sendReferralMessage))
	m.HandleFunc("POST /api/messages/{id}/read", protected(markReferralMessagesRead))
}

// Links remain plain text in the UI; validation avoids unsafe URL schemes.
func validProfessionalLinks(value string) bool {
	if len(value) > 2000 {
		return false
	}
	count := 0
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		count++
		if count > 10 || strings.ContainsAny(line, "\r\t ") {
			return false
		}
		parsed, err := url.Parse(line)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
			return false
		}
	}
	return true
}
