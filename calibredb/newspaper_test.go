package calibredb

import (
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestNewspaperDatesIgnoresSeriesAndUsesTitleDate(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s' '[{"title":"Hilpoltsteiner Kurier vom 18.07.2026","pubdate":"2026-07-17T23:00:00Z"},{"title":"Hilpoltsteiner Kurier — 2026-12-04","pubdate":"2026-12-04T00:00:00Z"},{"title":"Other vom 01.12.2026","pubdate":"2026-12-01T00:00:00Z"}]'
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "calibredb"), []byte(script), 0755))
	t.Setenv("PATH", dir)
	dates, err := New("library").NewspaperDates("Hilpoltsteiner Kurier")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"2026-07-18": true, "2026-12-04": true}, dates)
}

func TestNewspaperTitleDate(t *testing.T) {
	for _, title := range []string{"Hilpoltsteiner Kurier vom 04.12.2026", "Hilpoltsteiner Kurier — 2026-12-04"} {
		date, ok := newspaperTitleDate("Hilpoltsteiner Kurier", title)
		require.True(t, ok)
		require.Equal(t, "2026-12-04", date)
	}
	for _, title := range []string{"Other vom 04.12.2026", "Hilpoltsteiner Kurier vom 99.12.2026", "Hilpoltsteiner Kurier extra vom 04.12.2026"} {
		_, ok := newspaperTitleDate("Hilpoltsteiner Kurier", title)
		require.False(t, ok)
	}
}
