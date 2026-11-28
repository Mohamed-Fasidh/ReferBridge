package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSavedSearchInputValidation(t *testing.T) {
	name, filters, err := savedSearchInput(map[string]string{"name": "  Example  ", "skills": "Go, SQL, go", "currency": "usd", "period": "year", "salary_min": "0"})
	if err != nil || name != "Example" || filters["skills"] != "go,sql" || filters["currency"] != "USD" || filters["salary_min"] != "0" || filters["size"] != "10" {
		t.Fatal("saved search normalization failed")
	}
	for _, input := range []map[string]string{{"name": " "}, {"name": "Example", "page": "1"}, {"name": "Example", "salary_min": "10"}, {"name": "Example", "unexpected": "value"}} {
		if _, _, err = savedSearchInput(input); err == nil {
			t.Fatal("invalid saved search accepted")
		}
	}
}
func TestDisabledJobAlertConfiguration(t *testing.T) {
	t.Setenv("ENABLE_JOB_ALERT_SCANNER", "false")
	request := httptest.NewRequest("PUT", "/", strings.NewReader(`{"frequency":"daily"}`))
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()
	configureJobAlert(response, request, 1)
	if response.Code != 503 {
		t.Fatalf("disabled alert configuration returned %d", response.Code)
	}
}
func TestSavedSearchQueryValidation(t *testing.T) {
	_, filters, err := savedSearchInput(map[string]string{"name": "Example", "q": "Go", "skills": "Go, SQL"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		t.Fatal(err)
	}
	query, err := savedSearchQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseJobSearch(query)
	if err != nil || parsed.Q != "Go" || len(parsed.Skills) != 2 {
		t.Fatalf("saved filters changed: %v", err)
	}
	for _, bad := range []string{`null`, `{"unknown":"value"}`, `{"salary_min":"bad"}`} {
		if _, err = savedSearchQuery([]byte(bad)); err == nil {
			t.Fatal("invalid saved query accepted")
		}
	}
}
