package main

import (
	"net/url"
	"os"
	"strings"
)

// appleOAuthConfig is groundwork only; no Apple authentication routes are enabled.
type appleOAuthConfig struct {
	serviceID, teamID, keyID, privateKey, redirect string
}

func configuredAppleOAuth() (appleOAuthConfig, bool) {
	c := appleOAuthConfig{
		strings.TrimSpace(os.Getenv("APPLE_OAUTH_SERVICE_ID")),
		strings.TrimSpace(os.Getenv("APPLE_OAUTH_TEAM_ID")),
		strings.TrimSpace(os.Getenv("APPLE_OAUTH_KEY_ID")),
		os.Getenv("APPLE_OAUTH_PRIVATE_KEY"),
		strings.TrimSpace(os.Getenv("APPLE_OAUTH_REDIRECT_URL")),
	}
	u, err := url.Parse(c.redirect)
	if c.serviceID == "" || c.teamID == "" || c.keyID == "" || strings.TrimSpace(c.privateKey) == "" || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return appleOAuthConfig{}, false
	}
	return c, true
}
