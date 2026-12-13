package main

import (
	"fmt"
	"regexp"
	"time"
)

// Only match the actual role title, not the company or job description.
var euExcludeTitle = regexp.MustCompile(`(?i)\b(intern(ship)?|stage|stagiair(e)?|alternance|apprentice(ship)?|apprentissage|werkstudent(in)?|working student|student worker|student job|jobstudent|praktikum|praktikant(in)?|senior|sr\.?|director|head of|vice president|principal|team lead|marketing lead|growth lead|strategy lead|brand lead|category lead|insights lead|commercial lead|content lead|project lead|lead consultant|freelanc(e|er)|self-employed|brand ambassador|graphic designer|videographer|software developer|crm developer|phd|postdoctoral|chief executive|chief marketing)\b`)
var euRelevantTitle = regexp.MustCompile(`(?i)\b(marketing|marketeer|brand|growth|social media|content|insights?|consumer|shopper|market research|market analyst|market intelligence|research (executive|analyst|consultant|associate)|strategy|strategic|project|business development|category|crm|communications?|partnerships?|commercial|business analyst|sales analyst|pricing analyst|campaign|e-commerce|ecommerce|community|innovation|consult(ant|ing)|customer success|customer analytics|customer intelligence|customer journey|revenue operations|revops|sales operations|demand generation|competitive intelligence|marketing science|product analyst|audience analyst|media analytics|brand tracking)\b`)
var graduateTitle = regexp.MustCompile(`(?i)\b(graduate|trainee(ship)?|future leaders?|rotational (program(me)?|scheme)|leadership development (program(me)?|scheme)|early careers?|young professionals? (program(me)?|scheme)|emerging talent)\b`)
var irrelevantGraduateTitle = regexp.MustCompile(`(?i)\b(software|engineering|engineer|accounting|audit|actuarial|investment banking|tax|treasury|finance|nursing|pharmacy|medical doctor|cybersecurity|construction|mechanical|electrical)\b`)
var unrelatedTitle = regexp.MustCompile(`(?i)\b(software engineer|data engineer|solution architect|technical architect|crm developer|salesforce developer|financial analyst|accountant|business analyst (banking|bank|insurance|finance)|procurement|strategic buyer|category buyer|brand representative)\b`)

func isGraduateRole(title string) bool { return graduateTitle.MatchString(title) }

func relevantRole(title string) bool {
	if euExcludeTitle.MatchString(title) || unrelatedTitle.MatchString(title) {
		return false
	}
	if isGraduateRole(title) {
		return !irrelevantGraduateTitle.MatchString(title)
	}
	return euRelevantTitle.MatchString(title)
}

type searchCountry struct{ Location, Indeed string }

var searchCountries = []searchCountry{
	{"Belgium", "Belgium"}, {"France", "France"}, {"Netherlands", "Netherlands"}, {"Germany", "Germany"}, {"United Kingdom", "UK"},
}

// Two searches per country per run. Epoch hours avoid resetting
// the rotation at midnight; a regularly running workflow covers all groups.
var searchGroups = [][]string{
	{"marketing", "brand manager"},
	{"consumer insights", "shopper insights"},
	{"graduate programme", "graduate scheme"},
	{"CRM", "revenue operations"},
	{"market research", "research executive"},
	{"strategy analyst", "junior consultant"},
	{"marketing analyst", "customer insights"},
	{"management trainee", "graduate analyst"},
	{"business development", "category management"},
	{"market analyst", "market intelligence"},
	{"growth marketing", "performance marketing"},
	{"commercial analyst", "business analyst"},
	{"graduate program", "commercial graduate"},
	{"product marketing", "commercial excellence"},
	{"research consultant", "category development"},
	{"marketing graduate", "future leaders programme"},
	{"rotational programme", "graduate consultant"},
	{"social media", "content marketing"},
}

func searchGroupIndex(now time.Time) int { return int((now.Unix() / 3600) % int64(len(searchGroups))) }

func graduateSearchTerm(term string) bool { return isGraduateRole(term) }

func graduateDays(cfg Config) int {
	if cfg.GraduateMaxDaysOld > 0 {
		return cfg.GraduateMaxDaysOld
	}
	return 60
}

func fetchEuropeJobSpyJobs(cfg Config, sites []string) ([]Job, error) {
	groupIndex := searchGroupIndex(time.Now())
	terms := searchGroups[groupIndex]
	fmt.Printf("Europe/UK search group %d/%d: %v\n", groupIndex+1, len(searchGroups), terms)
	seen := make(map[string]bool)
	all := make([]Job, 0)
	successfulSearches := 0
	for _, country := range searchCountries {
		for _, term := range terms {
			searchCfg := cfg
			searchCfg.JobSpy.SearchTerm = term
			searchCfg.JobSpy.GoogleSearchTerm = fmt.Sprintf("%s jobs in %s", term, country.Location)
			searchCfg.JobSpy.Location = country.Location
			searchCfg.JobSpy.CountryIndeed = country.Indeed
			// Don't request fulltime only: fixed-term contracts and graduate jobs
			// are not consistently classified across sites. Filter explicit types later.
			searchCfg.JobSpy.JobType = ""
			searchCfg.JobSpy.ResultsWanted = 15
			if graduateSearchTerm(term) {
				searchCfg.JobSpy.HoursOld = graduateDays(cfg) * 24
				searchCfg.JobSpy.ResultsWanted = 25
			} else if cfg.MaxDaysOld > 0 {
				searchCfg.JobSpy.HoursOld = cfg.MaxDaysOld * 24
			}
			fmt.Printf("Searching %s | %s | last %d hours\n", country.Location, term, searchCfg.JobSpy.HoursOld)
			jobs, err := fetchJobSpyJobsForSites(searchCfg, sites)
			if err != nil {
				fmt.Printf("Warning: %s / %s: %v\n", country.Location, term, err)
				continue
			}
			successfulSearches++
			for _, job := range jobs {
				if seen[job.ID] || !relevantRole(roleTitle(job)) {
					continue
				}
				seen[job.ID] = true
				all = append(all, job)
			}
		}
	}
	if successfulSearches == 0 {
		return nil, fmt.Errorf("all European/UK JobSpy searches failed")
	}
	fmt.Printf("Europe/UK search: %d unique candidate jobs (%d successful queries)\n", len(all), successfulSearches)
	return all, nil
}
