package main

import "testing"

func TestAppleOAuthConfigurationRequiresAllValuesAndHTTPS(t *testing.T) {
	for _, key := range []string{"APPLE_OAUTH_SERVICE_ID", "APPLE_OAUTH_TEAM_ID", "APPLE_OAUTH_KEY_ID", "APPLE_OAUTH_PRIVATE_KEY", "APPLE_OAUTH_REDIRECT_URL"} {
		t.Setenv(key, "")
	}
	if _, ok := configuredAppleOAuth(); ok {
		t.Fatal("empty configuration accepted")
	}
	t.Setenv("APPLE_OAUTH_SERVICE_ID", "com.example.web")
	t.Setenv("APPLE_OAUTH_TEAM_ID", "TEAMID")
	t.Setenv("APPLE_OAUTH_KEY_ID", "KEYID")
	t.Setenv("APPLE_OAUTH_PRIVATE_KEY", "test key")
	for _, redirect := range []string{"http://example.test/callback", "https://user@example.test/callback", "https://example.test/callback#fragment"} {
		t.Setenv("APPLE_OAUTH_REDIRECT_URL", redirect)
		if _, ok := configuredAppleOAuth(); ok {
			t.Fatalf("invalid redirect accepted: %s", redirect)
		}
	}
	t.Setenv("APPLE_OAUTH_REDIRECT_URL", "https://example.test/api/oauth/apple/callback")
	if _, ok := configuredAppleOAuth(); !ok {
		t.Fatal("complete configuration rejected")
	}
}
