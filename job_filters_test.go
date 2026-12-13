package main

import (
	"testing"
	"time"
)

func testFilterConfig() {
	initFilters(Config{Keywords: []string{"marketing", "market analyst", "consumer insights", "research executive", "commercial analyst", "graduate", "crm", "market research"}, Locations: []string{"uk", "london", "united kingdom", "belgium", "france", "germany", "netherlands", "remote"}, MaxExperienceYears: 3, MaxDaysOld: 7, GraduateMaxDaysOld: 60})
}
func TestNewFilters(t *testing.T) {
	testFilterConfig()
	now := time.Now()
	cases := []struct {
		name string
		job  Job
		want bool
	}{
		{"UK code", Job{Role: "Market Analyst", Location: "Leicester, UK", Date: now}, true},
		{"British city", Job{Role: "Consumer Insights Analyst", Location: "London", Date: now}, true},
		{"graduate 40 days", Job{Role: "Graduate Scheme 2027", Location: "Bristol, GB", Date: now.AddDate(0, 0, -40)}, true},
		{"graduate too old", Job{Role: "Graduate Programme", Location: "London", Date: now.AddDate(0, 0, -70)}, false},
		{"ordinary old", Job{Role: "Market Analyst", Location: "London", Date: now.AddDate(0, 0, -12)}, false},
		{"internships accepted", Job{Role: "Marketing Analyst", Location: "London", Description: "Internship experience accepted. Report to the Head of Marketing. 1–2 years of experience."}, true},
		{"senior", Job{Role: "Senior Marketing Analyst", Location: "London"}, false},
		{"intern", Job{Role: "Marketing Intern", Location: "London"}, false},
		{"student contract", Job{Role: "Marketing Assistant", Location: "London", JobType: "internship"}, false},
		{"CDD", Job{Role: "Marketing Specialist", Location: "London", JobType: "contract"}, true},
		{"experience", Job{Role: "Market Analyst", Location: "London", Description: "Minimum 5 years of relevant experience."}, false},
		{"company age", Job{Role: "Market Analyst", Location: "London", Description: "Established 50 years ago. 2 years of experience."}, true},
		{"range", Job{Role: "Market Analyst", Location: "London", Description: "3–5 years of experience."}, true},
		{"not in target geography", Job{Role: "Market Analyst", Location: "Kyiv, Ukraine", Description: "Our offices in London"}, false},
		{"research executive", Job{Role: "Research Executive", Location: "Manchester, UK"}, true},
		{"unrelated graduate", Job{Role: "Graduate Software Engineer", Location: "London"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isEligibleJob(c.job); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}
func TestRiskAndDedup(t *testing.T) {
	testFilterConfig()
	j := Job{ID: "a", Role: "Marketing Analyst", Company: "Example", Location: "London", Source: "LinkedIn", Link: "https://example.com/job/1?utm_source=x", Description: "Fluent German required. We do not offer visa sponsorship."}
	if jobRiskLabel(j) == "" {
		t.Fatal("missing flags")
	}
	k := j
	k.ID = "b"
	k.Source = "Indeed"
	k.Link = "https://example.com/job/1?utm_source=y"
	if jobURLKey(j.Link) != jobURLKey(k.Link) {
		t.Fatal("tracking URL dedup")
	}
	if jobURLKey("https://example.com/job?id=1") == jobURLKey("https://example.com/job?id=2") {
		t.Fatal("ATS IDs lost")
	}
	if len(selectNewJobs([]Job{j, k}, map[string]int64{})) != 1 {
		t.Fatal("duplicate notification")
	}
	if len(selectNewJobs([]Job{k}, map[string]int64{jobURLKey(j.Link): time.Now().Unix()})) != 0 {
		t.Fatal("history URL dedup")
	}
}
func TestRotation(t *testing.T) {
	seen := map[int]bool{}
	start := time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)
	for i := 0; i < len(searchGroups); i++ {
		seen[searchGroupIndex(start.Add(time.Duration(i)*time.Hour))] = true
	}
	if len(seen) != len(searchGroups) {
		t.Fatal("rotation skips groups")
	}
	if len(searchCountries) != 5 || searchCountries[4].Indeed != "UK" {
		t.Fatal("UK missing")
	}
}
func TestJobSpyMetadata(t *testing.T) {
	j, ok := jobFromJobSpyRecord(jobSpyRecord{ID: "1", Site: "indeed", Title: "Market Analyst", Company: "Example", Location: "Leeds, UK", JobURL: "https://example.com/job/1", JobType: "contract"})
	if !ok || j.Role != "Market Analyst" || j.Location != "Leeds, UK" || j.JobType != "contract" {
		t.Fatalf("bad metadata: %+v", j)
	}
}
