package donaukurier

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Opt-in live diagnostic: writes no credentials or signed URLs.
func TestLiveMatchingPreview(t *testing.T) {
	if os.Getenv("DONAUKURIER_MATCH_PREVIEW") != "1" {
		t.Skip("live diagnostic")
	}
	d := New(os.Getenv("DONAUKURIER_USERNAME"), os.Getenv("DONAUKURIER_PASSWORD"))
	issues, err := d.ListIssues(HILPOLTSTEINER_KURIER)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.login(); err != nil {
		t.Fatal(err)
	}
	for _, info := range issues {
		date := info.PublishingDate.String()
		if date != "2026-12-02" && date != "2026-12-03" {
			continue
		}
		cp := info.Annotations[AnnotationContentPackageID].(int)
		pub, err := d.getPublicationID(cp)
		if err != nil {
			t.Fatal(err)
		}
		var rd requestDownloadResponse
		if err = d.apiGet(fmt.Sprintf("/Session/SessionService.svc/json/RequestDownload/%d/%d/%d/%d/0/Subscription", d.userID, d.sessionID, d.subscriptionID, cp), &rd); err != nil {
			t.Fatal(err)
		}
		var creds downloadCredentials
		if err = d.apiGet(fmt.Sprintf("/GetDownloadCredentials/%d/%d/%d", d.userID, d.sessionID, rd.DownloadID), &creds); err != nil {
			t.Fatal(err)
		}
		raw, err := d.epubAsset(strings.ReplaceAll(creds.JsonPattern, "%JSON_NAME%", fmt.Sprintf("GetPublicationContentItems-%d", pub)), 16<<20)
		if err != nil {
			t.Fatal(err)
		}
		var c epubContent
		if err = json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		sort.SliceStable(c.Content, func(i, j int) bool { return c.Content[i].PageNumber < c.Content[j].PageNumber })
		fallback := map[int]string{}
		byTarget := map[string]epubArticle{}
		for i, a := range c.Content {
			name := fmt.Sprintf("article-%d.xhtml", i+1)
			byTarget[name] = a
			if fallback[a.PageNumber] == "" {
				fallback[a.PageNumber] = name
			}
		}
		fmt.Printf("\n## %s\n\n| Source page | Teaser / source title | Target page | Selected title | Resolution |\n|---|---|---|---|---|\n", date)
		for _, a := range c.Content {
			title, text := articleText(a)
			targets := articlePageTargets(a, c.Content, fallback)
			seen := map[int]bool{}
			for _, m := range pageReference.FindAllStringSubmatch(text, -1) {
				page, _ := strconv.Atoi(m[1])
				if seen[page] {
					continue
				}
				seen[page] = true
				target, ok := byTarget[targets[page]]
				chosen, _ := articleText(target)
				if chosen == "" {
					chosen = "(untitled article)"
				}
				method := "text match"
				if !ok {
					method = "no article on page"
					chosen = "—"
				} else if targets[page] == fallback[page] {
					// Distinguish a successful match to the first article from a fallback.
					altered := map[int]string{}
					for p, v := range fallback {
						altered[p] = v
					}
					altered[page] = "fallback-marker"
					if articlePageTargets(a, c.Content, altered)[page] == "fallback-marker" {
						method = "first-article fallback"
					} else {
						method = "text match (also first article)"
					}
				}
				fmt.Printf("| %d | %s | %d | %s | %s |\n", a.PageNumber, strings.ReplaceAll(title, "|", "/"), page, strings.ReplaceAll(chosen, "|", "/"), method)
			}
		}
	}
}
