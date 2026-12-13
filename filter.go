package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	keywords, locations, excludeKeywords     []string
	maxExpYears, maxDaysOld, maxGraduateDays int
)

// Require an experience phrase, not just any reference to a number of years.
var expPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(\d+)\s*\+?\s*(?:(?:-|–|to)\s*\d+\s*)?(?:years?|yrs?)\s+(?:of\s+)?(?:(?:relevant|professional|work|prior|practical|related|industry|commercial|marketing|hands-on)\s+){0,3}experience\b`),
	regexp.MustCompile(`(?i)\b(?:experience|exp)\s+(?:of\s+)?(\d+)\s*\+?\s*(?:(?:-|–|to)\s*\d+\s*)?(?:years?|yrs?)\b`),
}
var countryCode = regexp.MustCompile(`(?i)(?:^|[,\s(])(?:BE|FR|NL|DE|UK|GB)(?:$|[,\s)])`)
var wordParts = regexp.MustCompile(`[^\pL\pN]+`)
var languageRisk = regexp.MustCompile(`(?i)(?:\b(?:fluent|native|business-fluent|proficient|professional proficiency|native-level)\s+(?:in\s+)?(?:french|dutch|german)\b|\b(?:french|dutch|german)\s+(?:language\s+)?(?:is\s+)?(?:mandatory|required|essential|a must|C1|C2)\b|\b(?:must|required to)\s+(?:be fluent in|speak)\s+(?:french|dutch|german)\b)`)
var visaRisk = regexp.MustCompile(`(?i)\b(?:no (?:work |employment |visa )?sponsorship (?:is )?(?:available|provided|offered)|(?:cannot|can not|unable to|do not|does not|will not|don't|doesn't)\s+(?:offer |provide |support )?(?:visa |work permit |employment visa )?sponsor(?:ship)?|(?:visa |work permit )sponsorship (?:is )?not (?:available|provided|offered)|unrestricted right to work|without (?:visa |work permit )?sponsorship)\b`)

func initFilters(cfg Config) {
	keywords, locations, excludeKeywords = cfg.Keywords, cfg.Locations, cfg.ExcludeKeywords
	maxExpYears, maxDaysOld, maxGraduateDays = cfg.MaxExperienceYears, cfg.MaxDaysOld, graduateDays(cfg)
	if maxExpYears == 0 {
		maxExpYears = 2
	}
}
func roleTitle(job Job) string {
	if job.Role != "" {
		return job.Role
	}
	return strings.SplitN(job.Title, " @ ", 2)[0]
}
func matchesKeyword(text string) bool {
	text = strings.ToLower(text)
	for _, k := range keywords {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if strings.Contains(text, strings.ToLower(k)) {
			return true
		}
	}
	return false
}
func matchesLocation(text string) bool {
	if len(locations) == 0 {
		return true
	}
	text = strings.ToLower(text)
	if countryCode.MatchString(text) {
		return true
	}
	for _, loc := range locations {
		loc = strings.ToLower(strings.TrimSpace(loc))
		if len(loc) <= 2 {
			continue
		}
		if strings.Contains(text, loc) {
			return true
		}
	}
	return false
}
func hasExcludedKeyword(title string) bool {
	title = strings.ToLower(title)
	for _, k := range excludeKeywords {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" && strings.Contains(title, k) {
			return true
		}
	}
	return false
}
func extractExperience(text string) int {
	// Use the first explicit experience phrase. A range uses its lower bound.
	first, years := len(text)+1, 0
	for _, pattern := range expPatterns {
		for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
			if m[0] >= first {
				continue
			}
			// Avoid interpreting explicit preferences as mandatory requirements.
			start := m[0] - 35
			if start < 0 {
				start = 0
			}
			end := m[1] + 35
			if end > len(text) {
				end = len(text)
			}
			context := strings.ToLower(text[start:end])
			if strings.Contains(context, "preferred") || strings.Contains(context, "nice to have") || strings.Contains(context, "up to") || strings.Contains(context, "a plus") {
				continue
			}
			fmt.Sscanf(text[m[2]:m[3]], "%d", &years)
			first = m[0]
		}
	}
	return years
}
func isRecentJobFor(date time.Time, days int, now time.Time) bool {
	return days <= 0 || date.IsZero() || !date.Before(now.AddDate(0, 0, -days).Truncate(24*time.Hour))
}
func isRecentJob(date time.Time) bool { return isRecentJobFor(date, maxDaysOld, time.Now()) }
func isEligibleJob(job Job) bool {
	role := roleTitle(job)
	if !relevantRole(role) || hasExcludedKeyword(role) {
		return false
	}
	if !isGraduateRole(role) && !matchesKeyword(role+" "+job.Description) {
		return false
	}
	typ := strings.ToLower(strings.TrimSpace(job.JobType))
	// Unknown and contract types remain eligible; reject explicit student/freelance/part-time-only types.
	if typ == "internship" || typ == "parttime" || typ == "part-time" || typ == "freelance" || typ == "volunteer" {
		return false
	}
	days := maxDaysOld
	if isGraduateRole(role) {
		days = maxGraduateDays
	}
	if !isRecentJobFor(job.Date, days, time.Now()) {
		return false
	}
	if extractExperience(role+"\n"+job.Description) > maxExpYears {
		return false
	}
	if job.Source == "RemoteOK" {
		return true
	}
	if job.Location != "" {
		return matchesLocation(job.Location)
	}
	// Legacy records/sources may not expose separate location fields.
	return matchesLocation(job.Title + " " + job.Link)
}

// Flags are deliberately not hard exclusions: phrases can appear in examples,
// optional requirements, or descriptions of a different market.
func jobRiskLabel(job Job) string {
	var flags []string
	if languageRisk.MatchString(roleTitle(job) + "\n" + job.Description) {
		flags = append(flags, "check local language")
	}
	if visaRisk.MatchString(job.Description) {
		flags = append(flags, "check work permit / sponsorship")
	}
	if len(flags) == 0 {
		return ""
	}
	return " [" + strings.Join(flags, "; ") + "]"
}

// Keep meaningful URL query parameters (ATS IDs); drop only common tracking keys.
func jobURLKey(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if u.Path == "" || u.Path == "/" {
		return ""
	}
	u.Scheme = "https"
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		low := strings.ToLower(k)
		if strings.HasPrefix(low, "utm_") || low == "source" || low == "referrer" || low == "trk" || low == "trackingid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return "dedup-url-" + shortHash(u.String())
}
func normalizeIdentity(s string) string {
	return strings.TrimSpace(wordParts.ReplaceAllString(strings.ToLower(s), " "))
}
func jobIdentityKey(job Job) string {
	if job.Role == "" || job.Company == "" || job.Location == "" {
		return ""
	}
	return normalizeIdentity(job.Role) + "|" + normalizeIdentity(job.Company) + "|" + normalizeIdentity(job.Location)
}
func selectNewJobs(jobs []Job, old map[string]int64) []Job {
	var result []Job
	seen := map[string]bool{}
	identities := map[string]string{}
	for _, j := range jobs {
		if j.ID == "" || seen[j.ID] || !isEligibleJob(j) {
			continue
		}
		key := jobURLKey(j.Link)
		if _, ok := old[j.ID]; ok {
			continue
		}
		if key != "" {
			if _, ok := old[key]; ok || seen[key] {
				continue
			}
		}
		identity := jobIdentityKey(j)
		if source, ok := identities[identity]; identity != "" && ok && source != j.Source {
			continue
		}
		seen[j.ID] = true
		if key != "" {
			seen[key] = true
		}
		if identity != "" {
			identities[identity] = j.Source
		}
		result = append(result, j)
	}
	return result
}
func initKeywords(cfg Config) { initFilters(cfg) }
