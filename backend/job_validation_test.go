package main

import (
	"net/url"
	"testing"
)

func TestJobSearchValidation(t *testing.T) {
	valid, err := parseJobSearch(url.Values{"workplace": {"remote"}, "salary_min": {"0"}, "currency": {"usd"}, "period": {"year"}, "skills": {"Go, SQL, go"}, "page": {"2"}, "size": {"5"}})
	if err != nil || valid.Currency != "USD" || valid.Min == nil || *valid.Min != 0 || len(valid.Skills) != 2 || valid.Page != 2 {
		t.Fatal("valid search rejected")
	}
	for _, input := range []url.Values{
		{"salary_min": {"10"}}, {"sort": {"salary_high"}}, {"page": {"0"}}, {"size": {"51"}}, {"workplace": {"fictional"}}, {"salary_min": {"20"}, "salary_max": {"10"}, "currency": {"USD"}, "period": {"year"}},
	} {
		if _, err = parseJobSearch(input); err == nil {
			t.Fatal("invalid search accepted")
		}
	}
	if got := likeLiteral(`a%_\b`); got != `%a\%\_\\b%` {
		t.Fatalf("wildcard escaping failed: %q", got)
	}
}
func TestJobInputValidation(t *testing.T) {
	base := map[string]string{"title": "Engineer", "company": "Example", "location": "Remote", "description": "Build things", "salary_min": "0", "salary_max": "10", "salary_currency": "usd", "salary_period": "hour", "skills": "Go, SQL, go"}
	j, err := parseJobInput(base)
	if err != nil || j.Currency != "USD" || len(j.Skills) != 2 || j.Min == nil || *j.Min != 0 {
		t.Fatal("valid listing rejected")
	}
	base["salary_period"] = ""
	if _, err = parseJobInput(base); err == nil {
		t.Fatal("salary without period accepted")
	}
	base["salary_period"] = "hour"
	base["salary_min"] = "11"
	if _, err = parseJobInput(base); err == nil {
		t.Fatal("reversed salary range accepted")
	}
}
