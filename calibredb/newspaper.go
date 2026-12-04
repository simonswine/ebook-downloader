package calibredb

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// NewspaperDates inventories actual issue dates rather than relying on series
// metadata, which is absent in newer PDF and EPUB imports.
func (c *CalibreDB) NewspaperDates(title string) (map[string]bool, error) {
	query := `title:"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(title) + `"`
	cmd := exec.Command("calibredb", "list", "--with-library", c.path, "--for-machine", "--fields", "title,pubdate", "--search", query)
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("inventory newspaper issues: %w", err)
	}
	var books []struct {
		Title   string
		Pubdate time.Time
	}
	if err = json.Unmarshal(raw, &books); err != nil {
		return nil, err
	}
	dates := map[string]bool{}
	for _, b := range books {
		if date, ok := newspaperTitleDate(title, b.Title); ok {
			dates[date] = true
		}
	}
	return dates, nil
}

// Parse both historical PDF titles and prototype EPUB titles. Explicit title
// dates avoid UTC/local-midnight discrepancies in historical publication dates.
func newspaperTitleDate(publication, title string) (string, bool) {
	for _, pattern := range []struct{ prefix, layout string }{{publication + " vom ", "02.01.2006"}, {publication + " — ", "2006-01-02"}} {
		if !strings.HasPrefix(title, pattern.prefix) {
			continue
		}
		date, err := time.Parse(pattern.layout, strings.TrimSpace(strings.TrimPrefix(title, pattern.prefix)))
		if err == nil {
			return date.Format("2006-01-02"), true
		}
	}
	return "", false
}
