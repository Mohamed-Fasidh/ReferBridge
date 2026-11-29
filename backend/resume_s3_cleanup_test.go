package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3ResumeCleanupIntegration(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	admin, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_s3_cleanup_" + random()[:16]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	database, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err = applyMigrations(ctx, database); err != nil {
		t.Fatal(err)
	}
	// Two distinct locations racing to initialize an empty backend cannot both
	// claim it. No provider operation or filesystem access is needed here.
	var bindingResults [2]error
	var wg sync.WaitGroup
	for i := range bindingResults {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bindingResults[i] = ensureResumeStorageBinding(ctx, database, configuredResume{backend: "local", locationHash: resumeLocationHash("local", strconv.Itoa(i))})
		}(i)
	}
	wg.Wait()
	if (bindingResults[0] == nil) == (bindingResults[1] == nil) {
		t.Fatal("conflicting locations were not serialized")
	}
	key := strings.Repeat("a", 64)
	if _, err = database.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('s3',$1)`, key); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/private-bucket/resumes/"+key || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(400)
			return
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	client := s3.New(s3.Options{Region: "us-east-1", BaseEndpoint: aws.String(server.URL), UsePathStyle: true, HTTPClient: server.Client(), RetryMaxAttempts: 1, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "synthetic", SecretAccessKey: "synthetic-secret"}, nil
	})})
	store, err := newS3ResumeStore(client, "private-bucket", "resumes")
	if err != nil {
		t.Fatal(err)
	}
	if processed, e := cleanupResumeObject(ctx, database, "s3", store); e == nil || processed {
		t.Fatal("simulated failure was not retained")
	}
	var retryScheduled bool
	if err = database.QueryRowContext(ctx, `SELECT attempts=1 AND completed_at IS NULL AND next_attempt_at>clock_timestamp() FROM resume_object_cleanup WHERE storage_backend='s3' AND object_key=$1`, key).Scan(&retryScheduled); err != nil || !retryScheduled {
		t.Fatalf("retry not scheduled: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE resume_object_cleanup SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE storage_backend='s3' AND object_key=$1`, key); err != nil {
		t.Fatal(err)
	}
	if processed, e := cleanupResumeObject(ctx, database, "s3", store); e != nil || !processed {
		t.Fatalf("retry failed: %v", e)
	}
	var completed bool
	if err = database.QueryRowContext(ctx, `SELECT completed_at IS NOT NULL FROM resume_object_cleanup WHERE storage_backend='s3' AND object_key=$1`, key).Scan(&completed); err != nil || !completed || calls.Load() != 2 {
		t.Fatalf("cleanup not completed: %v", err)
	}
	// Even if an inconsistent cleanup task exists, a referenced object must not
	// be sent to the storage service for deletion.
	activeKey := strings.Repeat("b", 64)
	var userID int64
	if err = database.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('s3-cleanup@example.invalid','synthetic',now()) RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `INSERT INTO user_resumes(user_id,storage_backend,object_key,content_type,size_bytes,sha256) VALUES($1,'s3',$2,'application/pdf',42,$3)`, userID, activeKey, strings.Repeat("c", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('s3',$1)`, activeKey); err != nil {
		t.Fatal(err)
	}
	if processed, e := cleanupResumeObject(ctx, database, "s3", store); e == nil || processed {
		t.Fatal("referenced object cleanup was accepted")
	}
	var deferred bool
	if err = database.QueryRowContext(ctx, `SELECT completed_at IS NULL AND attempts=1 AND next_attempt_at>clock_timestamp() FROM resume_object_cleanup WHERE storage_backend='s3' AND object_key=$1`, activeKey).Scan(&deferred); err != nil || !deferred || calls.Load() != 2 {
		t.Fatalf("referenced object was not protected: %v", err)
	}
	token := random()
	if _, err = database.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')`, tokenDigest(token), userID); err != nil {
		t.Fatal(err)
	}
	content := []byte("%PDF-1.7\nsynthetic\n%%EOF\n")
	writeAttempted := false
	err = uploadReservedResume(ctx, database, "s3", func(context.Context, string, []byte) error {
		writeAttempted = true
		return errors.New("synthetic storage failure")
	}, func(context.Context, []byte) error { return nil }, userID, token, content)
	if err == nil || !writeAttempted {
		t.Fatal("failed object write was not reported")
	}
	var preserved, reserved bool
	if err = database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$1 AND object_key=$2),EXISTS(SELECT 1 FROM resume_upload_reservations WHERE user_id=$1 AND storage_backend='s3')`, userID, activeKey).Scan(&preserved, &reserved); err != nil || !preserved || !reserved {
		t.Fatalf("failed upload did not preserve existing record and reservation: %v", err)
	}
	var received atomic.Int32
	uploadServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || !strings.HasPrefix(r.URL.Path, "/private-bucket/resumes/") || r.Header.Get("If-None-Match") != "*" || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(400)
			return
		}
		body, e := io.ReadAll(r.Body)
		if e != nil || string(body) != string(content) {
			w.WriteHeader(400)
			return
		}
		received.Add(1)
		w.WriteHeader(200)
	}))
	defer uploadServer.Close()
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "")
	t.Setenv("RESUME_S3_ENABLED", "true")
	t.Setenv("RESUME_S3_REGION", "us-east-1")
	t.Setenv("RESUME_S3_ACCESS_KEY_ID", "synthetic")
	t.Setenv("RESUME_S3_SECRET_ACCESS_KEY", "synthetic-secret")
	t.Setenv("RESUME_S3_BUCKET", "private-bucket")
	t.Setenv("RESUME_S3_PREFIX", "resumes")
	t.Setenv("RESUME_S3_ENDPOINT", uploadServer.URL)
	uploadConfig, err := configuredResumeStorageWithClient(uploadServer.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err = uploadReservedResume(ctx, database, uploadConfig.backend, uploadConfig.write, func(context.Context, []byte) error { return nil }, userID, token, content); err != nil {
		t.Fatalf("simulated S3 reserved upload failed: %v", err)
	}
	var replaced, oldQueued bool
	if err = database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$1 AND storage_backend='s3' AND object_key<>$2),EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend='s3' AND object_key=$2 AND completed_at IS NULL)`, userID, activeKey).Scan(&replaced, &oldQueued); err != nil || !replaced || !oldQueued || received.Load() != 1 {
		t.Fatalf("S3 upload did not replace metadata and queue prior object: %v", err)
	}
	var uploadedKey string
	if err = database.QueryRowContext(ctx, `SELECT object_key FROM user_resumes WHERE user_id=$1`, userID).Scan(&uploadedKey); err != nil {
		t.Fatal(err)
	}
	var corrupt atomic.Bool
	readServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/private-bucket/resumes/"+uploadedKey || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(400)
			return
		}
		if corrupt.Load() {
			_, _ = w.Write([]byte("altered"))
			return
		}
		_, _ = w.Write(content)
	}))
	defer readServer.Close()
	readClient := s3.New(s3.Options{Region: "us-east-1", BaseEndpoint: aws.String(readServer.URL), UsePathStyle: true, HTTPClient: readServer.Client(), RetryMaxAttempts: 1, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "synthetic", SecretAccessKey: "synthetic-secret"}, nil
	})})
	readStore, err := newS3ResumeStore(readClient, "private-bucket", "resumes")
	if err != nil {
		t.Fatal(err)
	}
	got, media, err := readOwnResume(ctx, database, readStore, "s3", userID)
	if err != nil || string(got) != string(content) || media != "application/pdf" {
		t.Fatalf("S3 owner read failed: %v", err)
	}
	if _, _, err = readOwnResume(ctx, database, readStore, "s3", userID+1000000); err != sql.ErrNoRows {
		t.Fatalf("unrelated user read returned %v", err)
	}
	corrupt.Store(true)
	if _, _, err = readOwnResume(ctx, database, readStore, "s3", userID); err == nil {
		t.Fatal("altered S3 object accepted")
	}
	// Exercise the API handlers with the actual configured store, a TLS test
	// endpoint and a fake loopback scanner; no production services are used.
	var objectsMu sync.Mutex
	objects := map[string][]byte{}
	apiServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/private-bucket/resumes/") || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			w.WriteHeader(400)
			return
		}
		objectsMu.Lock()
		defer objectsMu.Unlock()
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" {
				w.WriteHeader(400)
				return
			}
			objects[r.URL.Path], _ = io.ReadAll(r.Body)
		case http.MethodGet:
			data, found := objects[r.URL.Path]
			if !found {
				w.WriteHeader(404)
				return
			}
			_, _ = w.Write(data)
		default:
			w.WriteHeader(405)
		}
	}))
	defer apiServer.Close()
	t.Setenv("RESUME_S3_ENDPOINT", apiServer.URL)
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	address, scanDone := syntheticResumeScanner(t, "stream: OK\x00")
	t.Setenv("RESUME_SCANNER_ADDRESS", address)
	previousDB := db
	db = database
	defer func() { db = previousDB }()
	configure := func() (configuredResume, error) { return configuredResumeStorageWithClient(apiServer.Client()) }
	apiConfig, err := configure()
	if err != nil {
		t.Fatal(err)
	}
	if err = ensureResumeStorageBinding(ctx, database, apiConfig); err == nil {
		t.Fatal("unbound legacy S3 objects accepted")
	}
	// Reconcile only the synthetic test data, with the known fixture location.
	if _, err = database.ExecContext(ctx, `INSERT INTO resume_storage_bindings(storage_backend,location_hash) VALUES('s3',$1)`, apiConfig.locationHash); err != nil {
		t.Fatal(err)
	}
	if err = ensureResumeStorageBinding(ctx, database, apiConfig); err != nil {
		t.Fatalf("bound location rejected: %v", err)
	}
	changed := apiConfig
	changed.locationHash = resumeLocationHash("s3", "different location")
	if err = ensureResumeStorageBinding(ctx, database, changed); err == nil {
		t.Fatal("different S3 location accepted")
	}
	request := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader(string(content)))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	uploadResumeWithStorage(response, request, userID, configure)
	if response.Code != 200 {
		t.Fatalf("S3 API upload returned %d", response.Code)
	}
	if err = <-scanDone; err != nil {
		t.Fatal(err)
	}
	linkRequest := httptest.NewRequest(http.MethodPost, "/api/account/resume/link", nil)
	linkRequest.Header.Set("Authorization", "Bearer "+token)
	linkResponse := httptest.NewRecorder()
	resumeAccessWithStorage(linkResponse, linkRequest, userID, configure)
	var link struct {
		URL string `json:"url"`
	}
	if linkResponse.Code != 200 || json.Unmarshal(linkResponse.Body.Bytes(), &link) != nil || !strings.HasPrefix(link.URL, "/api/account/resume#download_token=") {
		t.Fatalf("S3 API link returned %d", linkResponse.Code)
	}
	download := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	download.Header.Set("Authorization", "Bearer "+token)
	download.Header.Set("X-Resume-Download-Token", strings.TrimPrefix(link.URL, "/api/account/resume#download_token="))
	downloadResponse := httptest.NewRecorder()
	resumeAccessWithStorage(downloadResponse, download, userID, configure)
	if downloadResponse.Code != 200 || downloadResponse.Body.String() != string(content) {
		t.Fatalf("S3 API download returned %d", downloadResponse.Code)
	}
	unauthorized := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	unauthorized.Header.Set("Authorization", "Bearer "+random())
	unauthorized.Header.Set("X-Resume-Download-Token", strings.TrimPrefix(link.URL, "/api/account/resume#download_token="))
	unauthorizedResponse := httptest.NewRecorder()
	resumeAccessWithStorage(unauthorizedResponse, unauthorized, userID, configure)
	if unauthorizedResponse.Code != 401 {
		t.Fatalf("S3 API invalid session returned %d", unauthorizedResponse.Code)
	}
	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/account/resume", nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+token)
	deleteResponse := httptest.NewRecorder()
	resumeAccessWithStorage(deleteResponse, deleteRequest, userID, configure)
	if deleteResponse.Code != 200 {
		t.Fatalf("S3 API deletion returned %d", deleteResponse.Code)
	}
	afterDelete := httptest.NewRecorder()
	resumeAccessWithStorage(afterDelete, download, userID, configure)
	if afterDelete.Code != 404 {
		t.Fatalf("S3 API download after deletion returned %d", afterDelete.Code)
	}
	docx, err := os.ReadFile("testdata/synthetic-resume.docx")
	if err != nil {
		t.Fatal(err)
	}
	docxAddress, docxScanDone := syntheticResumeScanner(t, "stream: OK\x00")
	t.Setenv("RESUME_SCANNER_ADDRESS", docxAddress)
	docxUpload := httptest.NewRequest(http.MethodPut, "/api/account/resume", bytes.NewReader(docx))
	docxUpload.Header.Set("Authorization", "Bearer "+token)
	docxResult := httptest.NewRecorder()
	uploadResumeWithStorage(docxResult, docxUpload, userID, configure)
	if docxResult.Code != 200 {
		t.Fatalf("generated DOCX upload returned %d", docxResult.Code)
	}
	if err = <-docxScanDone; err != nil {
		t.Fatal(err)
	}
	docxLink := httptest.NewRecorder()
	resumeAccessWithStorage(docxLink, linkRequest, userID, configure)
	if docxLink.Code != 200 || json.Unmarshal(docxLink.Body.Bytes(), &link) != nil {
		t.Fatalf("DOCX link returned %d", docxLink.Code)
	}
	docxDownload := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	docxDownload.Header.Set("Authorization", "Bearer "+token)
	docxDownload.Header.Set("X-Resume-Download-Token", strings.TrimPrefix(link.URL, "/api/account/resume#download_token="))
	docxResult = httptest.NewRecorder()
	resumeAccessWithStorage(docxResult, docxDownload, userID, configure)
	if docxResult.Code != 200 || !bytes.Equal(docxResult.Body.Bytes(), docx) || docxResult.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Fatalf("DOCX download returned %d", docxResult.Code)
	}
}
