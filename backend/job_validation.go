package main

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func enumValue(value string, allowed ...string) bool {
	if value == "" {
		return true
	}
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
func skillsList(raw string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	for _, part := range strings.Split(raw, ",") {
		skill := strings.ToLower(strings.TrimSpace(part))
		if len(skill) == 0 || len(skill) > 64 {
			return nil, errors.New("Invalid skill")
		}
		if !seen[skill] {
			seen[skill] = true
			out = append(out, skill)
		}
	}
	if len(out) > 20 {
		return nil, errors.New("At most 20 skills are allowed")
	}
	return out, nil
}
func optionalAmount(raw string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || n > 1000000000 {
		return nil, errors.New("Invalid salary")
	}
	return &n, nil
}
func likeLiteral(value string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value) + "%"
}

type jobInput struct {
	Title, Company, Location, Description, Workplace, Employment, Experience, Currency, Period string
	Min, Max                                                                                   *int64
	Skills                                                                                     []string
}

func parseJobInput(b map[string]string) (jobInput, error) {
	var j jobInput
	for _, k := range []string{"title", "company", "location", "description"} {
		if !valid(b[k]) {
			return j, errors.New("Title, company, location and description are required")
		}
	}
	j.Title = strings.TrimSpace(b["title"])
	j.Company = strings.TrimSpace(b["company"])
	j.Location = strings.TrimSpace(b["location"])
	j.Description = strings.TrimSpace(b["description"])
	j.Workplace = b["workplace_type"]
	j.Employment = b["employment_type"]
	j.Experience = b["experience_level"]
	j.Currency = strings.ToUpper(strings.TrimSpace(b["salary_currency"]))
	j.Period = b["salary_period"]
	if !enumValue(j.Workplace, "remote", "hybrid", "onsite") || !enumValue(j.Employment, "full_time", "part_time", "contract", "internship", "temporary") || !enumValue(j.Experience, "entry", "mid", "senior", "lead") || !enumValue(j.Period, "hour", "month", "year") || (j.Currency != "" && !currencyCode.MatchString(j.Currency)) {
		return j, errors.New("Invalid listing attributes")
	}
	var err error
	j.Min, err = optionalAmount(b["salary_min"])
	if err != nil {
		return j, err
	}
	j.Max, err = optionalAmount(b["salary_max"])
	if err != nil {
		return j, err
	}
	if j.Min != nil && j.Max != nil && *j.Min > *j.Max {
		return j, errors.New("Salary minimum exceeds maximum")
	}
	if (j.Min != nil || j.Max != nil) && (j.Currency == "" || j.Period == "") {
		return j, errors.New("Salary currency and period are required")
	}
	j.Skills, err = skillsList(b["skills"])
	return j, err
}

type jobSearch struct {
	Q, Location, Company, Workplace, Employment, Experience, Currency, Period, Sort string
	Min, Max                                                                        *int64
	Skills                                                                          []string
	Days, Page, Size                                                                int
}

func parseJobSearch(q url.Values) (jobSearch, error) {
	j := jobSearch{Q: strings.TrimSpace(q.Get("q")), Location: strings.TrimSpace(q.Get("location")), Company: strings.TrimSpace(q.Get("company")), Workplace: q.Get("workplace"), Employment: q.Get("employment"), Experience: q.Get("experience"), Currency: strings.ToUpper(strings.TrimSpace(q.Get("currency"))), Period: q.Get("period"), Sort: q.Get("sort"), Page: 1, Size: 10}
	if len(j.Q) > 200 || len(j.Location) > 200 || len(j.Company) > 200 || !enumValue(j.Workplace, "remote", "hybrid", "onsite") || !enumValue(j.Employment, "full_time", "part_time", "contract", "internship", "temporary") || !enumValue(j.Experience, "entry", "mid", "senior", "lead") || !enumValue(j.Period, "hour", "month", "year") || (j.Currency != "" && !currencyCode.MatchString(j.Currency)) {
		return j, errors.New("Invalid search filters")
	}
	var err error
	j.Min, err = optionalAmount(q.Get("salary_min"))
	if err != nil {
		return j, err
	}
	j.Max, err = optionalAmount(q.Get("salary_max"))
	if err != nil {
		return j, err
	}
	if j.Min != nil && j.Max != nil && *j.Min > *j.Max {
		return j, errors.New("Salary minimum exceeds maximum")
	}
	if j.Sort == "" {
		j.Sort = "newest"
	}
	if !enumValue(j.Sort, "newest", "oldest", "salary_high", "salary_low") {
		return j, errors.New("Invalid sort")
	}
	if (j.Min != nil || j.Max != nil || j.Sort == "salary_high" || j.Sort == "salary_low") && (j.Currency == "" || j.Period == "") {
		return j, errors.New("Choose currency and period for salary comparisons")
	}
	if raw := q.Get("days"); raw != "" {
		j.Days, err = strconv.Atoi(raw)
		if err != nil || j.Days < 1 || j.Days > 365 {
			return j, errors.New("Invalid date filter")
		}
	}
	if raw := q.Get("page"); raw != "" {
		j.Page, err = strconv.Atoi(raw)
		if err != nil || j.Page < 1 || j.Page > 10000 {
			return j, errors.New("Invalid page")
		}
	}
	if raw := q.Get("size"); raw != "" {
		j.Size, err = strconv.Atoi(raw)
		if err != nil || j.Size < 5 || j.Size > 50 {
			return j, errors.New("Invalid page size")
		}
	}
	j.Skills, err = skillsList(q.Get("skills"))
	return j, err
}
