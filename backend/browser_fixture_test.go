package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// An opt-in, loopback-only fixture for testing the actual built UI with
// synthetic accounts. It deliberately retains its isolated test schema.
func TestBrowserLiveFixture(t *testing.T) {
	if os.Getenv("REFERBRIDGE_BROWSER_TEST") != "1" {
		t.Skip("browser fixture not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() != "15432" || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("browser fixture requires the isolated local test database")
	}
	root := `D:\Download\ReferBridge_Upgrade_20261127_083839`
	dist, err := filepath.Abs(os.Getenv("REFERBRIDGE_BROWSER_DIST"))
	if err != nil || !strings.HasPrefix(strings.ToLower(dist), strings.ToLower(root+`\`)) {
		t.Fatal("frontend files must be inside the D: workspace")
	}
	stopPath, err := filepath.Abs(os.Getenv("REFERBRIDGE_BROWSER_STOP_FILE"))
	if err != nil || !strings.HasPrefix(strings.ToLower(stopPath), strings.ToLower(root+`\tools\browser-test\`)) {
		t.Fatal("stop file must be inside the D: test directory")
	}
	if _, err = os.Stat(stopPath); !os.IsNotExist(err) {
		t.Fatal("stop file must not already exist")
	}
	if _, err = os.Stat(filepath.Join(dist, "index.html")); err != nil {
		t.Fatal("built frontend not found")
	}
	admin, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	schema := os.Getenv("REFERBRIDGE_BROWSER_SHARED_SCHEMA")
	primary := schema == ""
	if primary {
		schema = "rb_browser_test_" + random()[:16]
	} else if !regexp.MustCompile(`^rb_browser_test_[a-f0-9]{16}$`).MatchString(schema) {
		t.Fatal("invalid synthetic browser schema")
	}
	if primary {
		if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
			t.Fatal(err)
		}
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	isolated, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolated.Close()
	if err = applyMigrations(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	previousDB, previousHub := db, liveUpdates
	db = isolated
	defer func() { db = previousDB; liveUpdates = previousHub }()
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	if os.Getenv("REFERBRIDGE_BROWSER_RESUME") == "1" {
		scanner, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer scanner.Close()
		go func() {
			for {
				conn, e := scanner.Accept()
				if e != nil {
					return
				}
				func() {
					defer conn.Close()
					_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
					var command [10]byte
					if _, e := io.ReadFull(conn, command[:]); e != nil || string(command[:]) != "zINSTREAM\x00" {
						return
					}
					for {
						var header [4]byte
						if _, e := io.ReadFull(conn, header[:]); e != nil {
							return
						}
						n := binary.BigEndian.Uint32(header[:])
						if n == 0 {
							break
						}
						if n > 32768 {
							return
						}
						if _, e := io.CopyN(io.Discard, conn, int64(n)); e != nil {
							return
						}
					}
					_, _ = io.WriteString(conn, "stream: OK\x00")
				}()
			}
		}()
		t.Setenv("RESUME_LOCAL_DEVELOPMENT", "true")
		t.Setenv("RESUME_SCANNER_ADDRESS", scanner.Addr().String())
		t.Setenv("RESUME_LOCAL_DIR", t.TempDir())
		t.Setenv("STATIC_DIR", "")
	}
	if os.Getenv("REFERBRIDGE_BROWSER_METRICS") == "1" {
		t.Setenv("METRICS_TOKEN", "synthetic-metrics-token-for-test-only")
	}
	if primary {
		var owner, requester, job int64
		password := hash("synthetic-browser-salt", "Browser-Test-123!")
		if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,display_name) VALUES('browser-owner@example.invalid',$1,now(),'Owner') RETURNING id", "synthetic-browser-salt:"+password).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,display_name) VALUES('browser-requester@example.invalid',$1,now(),'Requester') RETURNING id", "synthetic-browser-salt:"+password).Scan(&requester); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Synthetic browser job','Synthetic','Remote','Test only') RETURNING id", owner).Scan(&job); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, "INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'Synthetic referral')", requester, job); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("REFERBRIDGE_BROWSER_EXPORT") == "1" {
			var peerJob int64
			if err = db.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Peer browser job','Synthetic','Remote','Test only') RETURNING id`, requester).Scan(&peerJob); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'Owner export referral')`, owner, peerJob); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO reports(user_id,job_id,reason) VALUES($1,$2,'Owner export report'),($3,$4,'Peer private report')`, owner, peerJob, requester, job); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO job_verification_requests(job_id,requester_id,evidence,review_note) VALUES($1,$2,'Owner export evidence','Private review note'),($3,$4,'Peer private evidence',NULL)`, job, owner, peerJob, requester); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO applications(user_id,title_snapshot,company_snapshot,status) VALUES($1,'Export browser application','Synthetic','applied')`, owner); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO notification_preferences(user_id,message_in_app) VALUES($1,false)`, owner); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,title,body,dedupe_key) SELECT $1,'security','Browser export sample','Synthetic', 'browser-export:' || n FROM generate_series(1,1001) n`, owner); err != nil {
				t.Fatal(err)
			}
		}
		if os.Getenv("REFERBRIDGE_BROWSER_MFA") == "1" {
			key, err := queueKey()
			if err != nil {
				t.Fatal(err)
			}
			encrypted, err := seal(key, "JBSWY3DPEHPK3PXP")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, "INSERT INTO user_mfa(user_id,encrypted_secret,enabled_at) VALUES($1,$2,now())", owner, encrypted); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, "INSERT INTO oauth_authorizations(state_hash,encrypted_verifier,encrypted_nonce,nonce_hash,result_user_id,used_at,expires_at) VALUES($1,'x','x','x',$2,now(),now()+interval '5 minutes')", tokenDigest(strings.Repeat("a", 64)), owner); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		var count int
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email IN ('browser-owner@example.invalid','browser-requester@example.invalid')").Scan(&count); err != nil || count != 2 {
			t.Fatal("synthetic fixture accounts not found")
		}
	}
	if os.Getenv("REFERBRIDGE_BROWSER_REALTIME") != "false" {
		listenerCtx, stop := context.WithCancel(ctx)
		listener, err := startLiveUpdates(listenerCtx, u.String())
		if err != nil {
			stop()
			t.Fatal(err)
		}
		defer func() { stop(); listener.Close() }()
	} else {
		liveUpdates = nil
	}
	server := httptest.NewServer(applicationHandler(routes(), dist))
	defer server.Close()
	t.Logf("SYNTHETIC_BROWSER_URL=%s", server.URL)
	t.Logf("SYNTHETIC_BROWSER_SCHEMA=%s", schema)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("browser fixture timed out")
		case <-ticker.C:
			if _, err = os.Stat(stopPath); err == nil {
				return
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
}
