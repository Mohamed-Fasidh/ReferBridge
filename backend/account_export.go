package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Limit concurrent snapshot exports per process so slow downloads do not
// exhaust the database pool. Multiple server instances each enforce a limit.
var accountExportSlots = make(chan struct{}, 2)

// exportAccountData contains only explicitly selected, owner-scoped fields.
// It intentionally omits credentials, tokens, MFA secrets, other people's
// private content and administrative security data.
func exportAccountData(w http.ResponseWriter, r *http.Request, userID int64) {
	select {
	case accountExportSlots <- struct{}{}:
		defer func() { <-accountExportSlots }()
	default:
		w.Header().Set("Retry-After", "30")
		fail(w, http.StatusTooManyRequests, "Account export is busy. Please try again shortly.")
		return
	}
	// Give larger downloads more time than normal requests, while bounding the
	// lifetime of the snapshot and slow client connection.
	deadline := time.Now().Add(2 * time.Minute)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		fail(w, 503, "Account export unavailable")
		return
	}
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		fail(w, 503, "Account export unavailable")
		return
	}
	defer tx.Rollback()
	queries := []struct{ name, query string }{
		{"profile", `SELECT email,display_name,skills,bio,work_experience,education,professional_links,profile_visibility FROM users WHERE id=$1 AND deleted_at IS NULL`},
		{"applications", `SELECT id,job_id,title_snapshot,company_snapshot,status,notes,board_position,reminder_at,created_at,updated_at FROM applications WHERE user_id=$1 ORDER BY id LIMIT 1001`},
		{"application_status_history", `SELECT h.id,h.application_id,h.status,h.recorded_at,h.origin FROM application_status_history h JOIN applications a ON a.id=h.application_id WHERE a.user_id=$1 ORDER BY h.id LIMIT 1001`},
		{"interviews", `SELECT i.id,i.application_id,i.title,i.starts_at,i.time_zone,i.status,i.created_at,i.updated_at FROM interviews i JOIN applications a ON a.id=i.application_id WHERE a.user_id=$1 ORDER BY i.id LIMIT 1001`},
		{"interview_history", `SELECT h.id,h.interview_id,h.event,h.starts_at,h.time_zone,h.recorded_at FROM interview_history h JOIN interviews i ON i.id=h.interview_id JOIN applications a ON a.id=i.application_id WHERE a.user_id=$1 ORDER BY h.id LIMIT 1001`},
		{"posted_jobs", `SELECT id,title,company,location,description,workplace_type,employment_type,experience_level,salary_min,salary_max,salary_currency,salary_period,to_json(skills) AS skills,posted_at,expires_at FROM jobs WHERE owner_id=$1 ORDER BY id LIMIT 1001`},
		{"saved_searches", `SELECT id,name,filters,alert_frequency,created_at,updated_at FROM saved_job_searches WHERE user_id=$1 ORDER BY id LIMIT 1001`},
		{"saved_jobs", `SELECT job_id,created_at FROM saved_jobs WHERE user_id=$1 ORDER BY job_id LIMIT 1001`},
		{"outgoing_referrals", `SELECT id,job_id,title_snapshot,company_snapshot,message,status FROM referrals WHERE user_id=$1 ORDER BY id LIMIT 1001`},
		{"outgoing_referral_history", `SELECT h.id,h.referral_id,h.status,h.recorded_at,h.origin FROM referral_status_history h JOIN referrals r ON r.id=h.referral_id WHERE r.user_id=$1 ORDER BY h.id LIMIT 1001`},
		{"submitted_reports", `SELECT id,job_id,title_snapshot,company_snapshot,reason,resolved FROM reports WHERE user_id=$1 ORDER BY id LIMIT 1001`},
		{"submitted_verification_requests", `SELECT id,job_id,evidence,status,requested_at,reviewed_at FROM job_verification_requests WHERE requester_id=$1 ORDER BY id LIMIT 1001`},
		{"connections", `SELECT id,requester_id,recipient_id,status,created_at,updated_at FROM professional_connections WHERE requester_id=$1 OR recipient_id=$1 ORDER BY id LIMIT 1001`},
		{"blocks", `SELECT blocked_id,created_at FROM user_blocks WHERE blocker_id=$1 ORDER BY blocked_id LIMIT 1001`},
		{"notifications", `SELECT id,kind,title,body,created_at,read_at FROM notifications WHERE user_id=$1 ORDER BY id LIMIT 1001`},
		{"notification_preferences", `SELECT referral_in_app,message_in_app,referral_email,message_email,connection_in_app,interview_in_app,interview_email,application_in_app,application_email,job_alert_email FROM notification_preferences WHERE user_id=$1`},
		{"sent_referral_messages", `SELECT m.id,m.referral_id,m.message,m.created_at FROM referral_messages m JOIN referrals r ON r.id=m.referral_id WHERE m.sender_id=$1 AND (r.user_id=$1 OR r.owner_id=$1) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)) ORDER BY m.id LIMIT 1001`},
	}
	// The final brace is written only after every query and the snapshot commit
	// succeed. A failed or interrupted stream is invalid JSON, not a partial export.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if _, err = fmt.Fprintf(w, `{"generated_at":%q,"scope":%q`, time.Now().UTC().Format(time.RFC3339Nano), "Selected account data; credentials, security secrets and other users' private data are excluded."); err != nil {
		return
	}
	for _, section := range queries {
		rows, err := tx.QueryContext(ctx, strings.TrimSuffix(section.query, " LIMIT 1001"), userID)
		if err != nil {
			return
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return
		}
		if _, err = fmt.Fprintf(w, ",%q:[", section.name); err != nil {
			rows.Close()
			return
		}
		first := true
		for rows.Next() {
			values, ptrs := make([]any, len(cols)), make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if rows.Scan(ptrs...) != nil {
				rows.Close()
				return
			}
			item := map[string]any{}
			for i, name := range cols {
				if section.name == "saved_searches" && name == "filters" {
					var filters map[string]any
					var raw []byte
					switch v := values[i].(type) {
					case []byte:
						raw = v
					case string:
						raw = []byte(v)
					}
					if json.Unmarshal(raw, &filters) != nil || filters == nil {
						rows.Close()
						return
					}
					item[name] = filters
					continue
				}
				if section.name == "posted_jobs" && name == "skills" {
					var skills []string
					var raw []byte
					switch v := values[i].(type) {
					case []byte:
						raw = v
					case string:
						raw = []byte(v)
					}
					if json.Unmarshal(raw, &skills) != nil {
						rows.Close()
						return
					}
					item[name] = skills
					continue
				}
				if value, ok := values[i].([]byte); ok {
					item[name] = string(value)
				} else {
					item[name] = values[i]
				}
			}
			encoded, err := json.Marshal(item)
			if err != nil {
				rows.Close()
				return
			}
			if !first {
				if _, err = w.Write([]byte(",")); err != nil {
					rows.Close()
					return
				}
			}
			first = false
			if _, err = w.Write(encoded); err != nil {
				rows.Close()
				return
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return
		}
		if _, err = w.Write([]byte("]")); err != nil {
			return
		}
	}
	if err = tx.Commit(); err != nil {
		return
	}
	_, _ = w.Write([]byte("}"))
}
