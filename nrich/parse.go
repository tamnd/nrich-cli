// Package nrich: HTML parsing for nrich.maths.org pages.
package nrich

import (
	"regexp"
	"strconv"
	"strings"
)

// --- search result parsing ---

// articleRE matches a problem article block in NRICH HTML.
var articleRE = regexp.MustCompile(`(?s)<article[^>]*data-id="(\d+)"[^>]*data-type="problem"[^>]*>(.*?)</article>`)

// h3LinkRE extracts the title and href from an h3 link.
var h3LinkRE = regexp.MustCompile(`(?s)<h3[^>]*>.*?href="(/problems/([^"]+))"[^>]*>([^<]+)</a>`)

// keystagesRE extracts the age range from the keystages field.
var keystagesRE = regexp.MustCompile(`field--name-field-keystages[^>]*>([\s\S]*?)</div>`)

// shortDescRE extracts the short description.
var shortDescRE = regexp.MustCompile(`field--name-field-short-description[^>]*>([\s\S]*?)</div>`)

// parseSearchPage extracts SearchResult items from an HTML search or list page.
func parseSearchPage(body []byte) []SearchResult {
	html := string(body)
	matches := articleRE.FindAllStringSubmatch(html, -1)
	var results []SearchResult
	for _, m := range matches {
		id, _ := strconv.Atoi(m[1])
		content := m[2]

		var slug, title string
		if lm := h3LinkRE.FindStringSubmatch(content); lm != nil {
			slug = strings.TrimPrefix(lm[1], "/problems/")
			title = strings.TrimSpace(lm[3])
		}

		age := ""
		if km := keystagesRE.FindStringSubmatch(content); km != nil {
			age = stripHTML(km[1])
		}

		diff := parseDifficulty(content)

		desc := ""
		if dm := shortDescRE.FindStringSubmatch(content); dm != nil {
			desc = stripHTML(dm[1])
		}

		if slug == "" && title == "" {
			continue
		}

		results = append(results, SearchResult{
			ID:          id,
			Slug:        slug,
			Title:       title,
			Age:         age,
			Difficulty:  diff,
			Description: desc,
			URL:         BaseURL + "/problems/" + slug,
		})
	}
	return results
}

// parseDifficulty counts the difficulty stars from a problem HTML block.
func parseDifficulty(content string) int {
	// Prefer the "2 out of 3" hidden span
	if m := starHiddenRE.FindStringSubmatch(content); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			return n
		}
	}
	// Fall back to counting star_filled.svg occurrences in the difficulty field
	diffSection := extractDiffSection(content)
	return len(starFilledRE.FindAllString(diffSection, -1))
}

// diffSectionRE extracts the difficulty field div.
var diffSectionRE = regexp.MustCompile(`(?s)field--name-field-difficulty[^>]*>(.*?)</div>\s*</div>`)

func extractDiffSection(content string) string {
	if m := diffSectionRE.FindStringSubmatch(content); m != nil {
		return m[1]
	}
	return content
}

// --- problem page parsing ---

// nodeidRE extracts the node ID from a problem page.
var nodeidRE = regexp.MustCompile(`data-history-node-id="(\d+)"`)

// titleRE extracts the page title from h1.
var titleRE = regexp.MustCompile(`<h1[^>]*>([^<]+)</h1>`)

// panelOverviewRE extracts the problem body from the overview tab panel.
var panelOverviewRE = regexp.MustCompile(`(?s)id="panel-overview"[^>]*>(.*?)</div>\s*<div[^>]*id="panel-`)

// panelOverviewBodyRE extracts the body field within the overview panel.
var panelOverviewBodyRE = regexp.MustCompile(`(?s)field--name-body[^>]*>(.*?)</div>\s*</div>`)

// solutionTabRE checks for a solutions tab.
var solutionTabRE = regexp.MustCompile(`id="panel-solutions"`)

// parseProblemPage extracts Problem details from a problem page HTML.
func parseProblemPage(body []byte, slug string) *Problem {
	html := string(body)

	id := 0
	if m := nodeidRE.FindStringSubmatch(html); m != nil {
		id, _ = strconv.Atoi(m[1])
	}

	title := ""
	if m := titleRE.FindStringSubmatch(html); m != nil {
		title = strings.TrimSpace(m[1])
	}

	age := ""
	if m := keystagesRE.FindStringSubmatch(html); m != nil {
		age = stripHTML(m[1])
	}

	diff := parseDifficulty(html)

	desc := ""
	if m := shortDescRE.FindStringSubmatch(html); m != nil {
		desc = stripHTML(m[1])
	}

	body2 := ""
	// Try to get the overview panel body
	if m := panelOverviewRE.FindStringSubmatch(html); m != nil {
		panel := m[1]
		if bm := panelOverviewBodyRE.FindStringSubmatch(panel); bm != nil {
			body2 = stripHTML(bm[1])
		}
		if body2 == "" {
			body2 = stripHTML(panel)
		}
	} else {
		// Fallback: get field--name-body anywhere in page
		if bm := panelOverviewBodyRE.FindStringSubmatch(html); bm != nil {
			body2 = stripHTML(bm[1])
		}
	}

	solutionURL := ""
	if solutionTabRE.MatchString(html) && slug != "" {
		solutionURL = BaseURL + "/problems/" + slug + "/solution"
	}

	return &Problem{
		ID:          id,
		Slug:        slug,
		Title:       title,
		Age:         age,
		Difficulty:  diff,
		Description: desc,
		Body:        body2,
		URL:         BaseURL + "/problems/" + slug,
		SolutionURL: solutionURL,
	}
}

// --- tag page parsing ---

// tagLinkRE extracts tag links from the sidebar.
var tagLinkRE = regexp.MustCompile(`href="(/tags/([^"]+))"[^>]*>([^<]+)</a>`)

// parseTagsPage extracts Tag items from the NRICH search page sidebar.
func parseTagsPage(body []byte) []Tag {
	html := string(body)
	seen := map[string]bool{}
	var tags []Tag
	for _, m := range tagLinkRE.FindAllStringSubmatch(html, -1) {
		slug := m[2]
		name := strings.TrimSpace(m[3])
		if seen[slug] || slug == "" || name == "" {
			continue
		}
		seen[slug] = true
		tags = append(tags, Tag{
			Slug: slug,
			Name: name,
			URL:  BaseURL + "/tags/" + slug,
		})
	}
	return tags
}
