package main

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
)

const googleIssuer = "https://accounts.google.com"
const googleJWKS = "https://www.googleapis.com/oauth2/v3/certs"

type googleConfig struct{ clientID, secret, redirect string }

func configuredGoogleOAuth() (googleConfig, bool) {
	c := googleConfig{os.Getenv("GOOGLE_OAUTH_CLIENT_ID"), os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"), os.Getenv("GOOGLE_OAUTH_REDIRECT_URL")}
	u, e := url.Parse(c.redirect)
	if c.clientID == "" || c.secret == "" || e != nil || u.Scheme != "https" || u.Host == "" {
		return googleConfig{}, false
	}
	return c, true
}
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func startGoogleOAuth(w http.ResponseWriter, r *http.Request)         { startGoogleOAuthFor(w, r, 0) }
func startGoogleLink(w http.ResponseWriter, r *http.Request, u int64) { startGoogleOAuthFor(w, r, u) }
func startGoogleOAuthFor(w http.ResponseWriter, r *http.Request, linkUser int64) {
	c, ok := configuredGoogleOAuth()
	if !ok {
		fail(w, 503, "Google sign-in is not configured")
		return
	}
	key, e := queueKey()
	if e != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	state, verifier, nonce := random(), random(), random()
	encrypted, e := seal(key, verifier)
	if e != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	encryptedNonce, e := seal(key, nonce)
	if e != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	_, e = db.ExecContext(r.Context(), "INSERT INTO oauth_authorizations(state_hash,encrypted_verifier,encrypted_nonce,nonce_hash,link_user_id,expires_at) VALUES($1,$2,$3,$4,NULLIF($5,0),clock_timestamp()+interval '5 minutes')", tokenDigest(state), encrypted, encryptedNonce, tokenDigest(nonce), linkUser)
	if e != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	q := url.Values{"client_id": {c.clientID}, "redirect_uri": {c.redirect}, "response_type": {"code"}, "scope": {"openid email profile"}, "state": {state}, "nonce": {nonce}, "code_challenge": {pkceChallenge(verifier)}, "code_challenge_method": {"S256"}, "prompt": {"select_account"}}
	reply(w, 200, map[string]string{"url": "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode()})
}

type googleHeader struct{ Alg, Kid string }
type googleClaims struct {
	Iss, Sub, Email, Nonce, Azp string
	EmailVerified               bool `json:"email_verified"`
	Exp, Iat                    int64
	Aud                         json.RawMessage
}
type googleJWK struct{ Kid, Kty, Alg, Use, N, E string }
type googleKeySet struct{ Keys []googleJWK }

func googleIDToken(ctx *http.Request, idToken string, c googleConfig, nonce string) (googleClaims, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return googleClaims{}, errors.New("bad token")
	}
	decode := func(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
	headerBytes, e := decode(parts[0])
	if e != nil {
		return googleClaims{}, e
	}
	var h googleHeader
	if json.Unmarshal(headerBytes, &h) != nil || h.Alg != "RS256" || h.Kid == "" {
		return googleClaims{}, errors.New("bad header")
	}
	payload, e := decode(parts[1])
	if e != nil {
		return googleClaims{}, e
	}
	sig, e := decode(parts[2])
	if e != nil {
		return googleClaims{}, e
	}
	request, e := http.NewRequestWithContext(ctx.Context(), http.MethodGet, googleJWKS, nil)
	if e != nil {
		return googleClaims{}, e
	}
	response, e := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if e != nil {
		return googleClaims{}, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return googleClaims{}, errors.New("key service")
	}
	var keys googleKeySet
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&keys) != nil {
		return googleClaims{}, errors.New("bad keys")
	}
	var selected *googleJWK
	for i := range keys.Keys {
		if keys.Keys[i].Kid == h.Kid && keys.Keys[i].Kty == "RSA" && keys.Keys[i].Use == "sig" && keys.Keys[i].Alg == "RS256" {
			selected = &keys.Keys[i]
			break
		}
	}
	if selected == nil {
		return googleClaims{}, errors.New("unknown key")
	}
	n, e := base64.RawURLEncoding.DecodeString(selected.N)
	if e != nil {
		return googleClaims{}, e
	}
	eb, e := base64.RawURLEncoding.DecodeString(selected.E)
	if e != nil || len(eb) == 0 || len(eb) > 4 {
		return googleClaims{}, errors.New("bad key")
	}
	exponent := 0
	for _, b := range eb {
		exponent = exponent<<8 | int(b)
	}
	if exponent < 3 {
		return googleClaims{}, errors.New("bad key")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(&rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exponent}, crypto.SHA256, sum[:], sig) != nil {
		return googleClaims{}, errors.New("bad signature")
	}
	var claims googleClaims
	if json.Unmarshal(payload, &claims) != nil {
		return googleClaims{}, errors.New("bad claims")
	}
	now := time.Now().Unix()
	if (claims.Iss != "https://accounts.google.com" && claims.Iss != "accounts.google.com") || claims.Sub == "" || claims.Email == "" || !claims.EmailVerified || claims.Exp <= now || claims.Iat > now+60 || subtle.ConstantTimeCompare([]byte(tokenDigest(claims.Nonce)), []byte(tokenDigest(nonce))) != 1 {
		return googleClaims{}, errors.New("bad claims")
	}
	var audience string
	if json.Unmarshal(claims.Aud, &audience) != nil || audience != c.clientID {
		return googleClaims{}, errors.New("bad audience")
	}
	if claims.Azp != "" && claims.Azp != c.clientID {
		return googleClaims{}, errors.New("bad audience")
	}
	return claims, nil
}

func googleCallback(w http.ResponseWriter, r *http.Request) {
	state, code := r.URL.Query().Get("state"), r.URL.Query().Get("code")
	if len(state) != 64 || code == "" || len(code) > 8192 || r.URL.Query().Get("error") != "" {
		fail(w, 400, "Google sign-in was cancelled or invalid")
		return
	}
	c, ok := configuredGoogleOAuth()
	if !ok {
		fail(w, 503, "Google sign-in is not configured")
		return
	}
	var encrypted, encryptedNonce []byte
	var linked sql.NullInt64
	err := db.QueryRowContext(r.Context(), "SELECT encrypted_verifier,encrypted_nonce,link_user_id FROM oauth_authorizations WHERE state_hash=$1 AND expires_at>clock_timestamp() AND used_at IS NULL", tokenDigest(state)).Scan(&encrypted, &encryptedNonce, &linked)
	if err == sql.ErrNoRows {
		fail(w, 400, "Google sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "Google sign-in unavailable")
		return
	}
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	verifier, err := unseal(key, encrypted)
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	nonce, err := unseal(key, encryptedNonce)
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	form := url.Values{"code": {code}, "client_id": {c.clientID}, "client_secret": {c.secret}, "redirect_uri": {c.redirect}, "grant_type": {"authorization_code"}, "code_verifier": {verifier}}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	defer response.Body.Close()
	var token struct {
		IDToken string `json:"id_token"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&token) != nil || token.IDToken == "" {
		fail(w, 401, "Google sign-in could not be verified")
		return
	}
	claims, err := googleIDToken(r, token.IDToken, c, nonce)
	if err != nil {
		fail(w, 401, "Google sign-in could not be verified")
		return
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	address, emailErr := mail.ParseAddress(email)
	if emailErr != nil || address.Address != email || len(email) > 254 {
		fail(w, 401, "Google sign-in could not be verified")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	defer tx.Rollback()
	var userID int64
	err = tx.QueryRowContext(r.Context(), "SELECT user_id FROM oauth_identities WHERE provider='google' AND subject=$1 FOR UPDATE", claims.Sub).Scan(&userID)
	if err == nil {
		if linked.Valid && linked.Int64 != userID {
			fail(w, 409, "This Google account is already linked to another ReferBridge account")
			return
		}
	} else if err == sql.ErrNoRows {
		if linked.Valid {
			var active bool
			err = tx.QueryRowContext(r.Context(), "SELECT email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FROM users WHERE id=$1 FOR UPDATE", linked.Int64).Scan(&active)
			if err != nil || !active {
				fail(w, 401, "Sign in again before linking Google")
				return
			}
			userID = linked.Int64
		} else {
			err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE email=$1 FOR UPDATE", email).Scan(&userID)
			if err == nil {
				fail(w, 409, "Sign in with your existing account and link Google from Security settings")
				return
			}
			if err != sql.ErrNoRows {
				fail(w, 503, "Google sign-in is unavailable")
				return
			}
			salt := random()
			err = tx.QueryRowContext(r.Context(), "INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,clock_timestamp()) RETURNING id", email, salt+":"+hash(salt, random())).Scan(&userID)
			if err != nil {
				fail(w, 503, "Google sign-in is unavailable")
				return
			}
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO oauth_identities(provider,subject,user_id) VALUES('google',$1,$2)", claims.Sub, userID); err != nil {
			fail(w, 503, "Google sign-in is unavailable")
			return
		}
	} else {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	result, err := tx.ExecContext(r.Context(), "UPDATE oauth_authorizations SET used_at=clock_timestamp(),result_user_id=$1 WHERE state_hash=$2 AND used_at IS NULL AND expires_at>clock_timestamp()", userID, tokenDigest(state))
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	affected, _ := result.RowsAffected()
	if affected != 1 || tx.Commit() != nil {
		fail(w, 400, "Google sign-in expired")
		return
	}
	http.Redirect(w, r, "/?oauth_state="+url.QueryEscape(state), http.StatusSeeOther)
}

func completeGoogleOAuth(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if len(state) != 64 {
		fail(w, 400, "Google sign-in expired")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Google sign-in is unavailable")
		return
	}
	defer tx.Rollback()
	var userID int64
	var linked sql.NullInt64
	err = tx.QueryRowContext(r.Context(), "SELECT result_user_id FROM oauth_authorizations WHERE state_hash=$1 AND used_at IS NOT NULL AND completed_at IS NULL AND expires_at>clock_timestamp()", tokenDigest(state)).Scan(&userID)
	if err == sql.ErrNoRows {
		fail(w, 400, "Google sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "Google sign-in completion unavailable")
		return
	}
	// Recheck the account under lock at session issuance. A suspension or
	// deletion can occur after the provider callback but before completion.
	var active, mfaEnabled bool
	err = tx.QueryRowContext(r.Context(), `SELECT email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL,
 EXISTS(SELECT 1 FROM user_mfa WHERE user_id=users.id AND enabled_at IS NOT NULL)
 FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&active, &mfaEnabled)
	if err == sql.ErrNoRows || (err == nil && !active) {
		fail(w, 401, "Sign in unavailable")
		return
	}
	if err != nil {
		fail(w, 503, "Google sign-in completion unavailable")
		return
	}
	// Match account-management lock order and recheck the authorization after
	// acquiring the account lock: deletion or another completion may have won.
	err = tx.QueryRowContext(r.Context(), "SELECT link_user_id FROM oauth_authorizations WHERE state_hash=$1 AND result_user_id=$2 AND used_at IS NOT NULL AND completed_at IS NULL AND expires_at>clock_timestamp() FOR UPDATE", tokenDigest(state), userID).Scan(&linked)
	if err == sql.ErrNoRows {
		fail(w, 400, "Google sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "Google sign-in completion unavailable")
		return
	}
	if mfaEnabled {
		// Consume the OAuth completion and create a one-use MFA challenge in the
		// same transaction. No session exists until the challenge is verified.
		challenge := random()
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO mfa_login_challenges(token_hash,user_id,remember,expires_at) VALUES($1,$2,false,clock_timestamp()+interval '5 minutes')`, tokenDigest(challenge), userID); err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE oauth_authorizations SET completed_at=clock_timestamp() WHERE state_hash=$1`, tokenDigest(state))
		}
		if err != nil || tx.Commit() != nil {
			fail(w, 503, "Google sign-in completion unavailable")
			return
		}
		reply(w, 200, map[string]any{"mfa_required": true, "challenge": challenge})
		return
	}
	token := random()
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()+interval '24 hours')", tokenDigest(token), userID); err == nil {
		err = recordSecurityEvent(r.Context(), tx, userID, "oauth_login", r)
	}
	if err == nil {
		err = enqueueLoginAlert(r.Context(), tx, userID)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE oauth_authorizations SET completed_at=clock_timestamp() WHERE state_hash=$1", tokenDigest(state))
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Google sign-in completion unavailable")
		return
	}
	reply(w, 200, map[string]any{"token": token, "user_id": userID, "linked": linked.Valid})
}
