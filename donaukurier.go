package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/simonswine/ebook-downloader/calibredb"
	"github.com/simonswine/ebook-downloader/donaukurier"
	"github.com/simonswine/ebook-downloader/meta"
)

func newDonaukurier(cmd *cli.Command) *donaukurier.Donaukurier {
	return donaukurier.New(cmd.String("username"), cmd.String("password"))
}

func downloadDonaukurier(d *donaukurier.Donaukurier, issue *meta.Info, db *calibredb.CalibreDB) error {
	f, err := os.CreateTemp(".", ".donaukurier-*.epub")
	if err != nil {
		return err
	}

	defer os.Remove(f.Name())
	slog.Info("Downloading EPUB issue", "date", issue.PublishingDate, "path", f.Name())
	err = d.DownloadEPUB(issue, f)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if db == nil {
		path := fmt.Sprintf("donaukurier-%s.epub", issue.PublishingDate.String())
		if err := os.Link(f.Name(), path); err != nil {
			return err
		}
	}

	if db != nil {
		if err := db.AddBook(f.Name()); err != nil {
			return err
		}
	}

	return nil
}

var donaukurierCmd = &cli.Command{
	Name: "donaukurier",
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:     "username",
			Required: true,
			Sources: cli.ValueSourceChain{
				Chain: []cli.ValueSource{
					cli.EnvVar("DONAUKURIER_USERNAME"),
				},
			},
		},
		&cli.StringFlag{
			Name:     "password",
			Required: true,
			Sources: cli.ValueSourceChain{
				Chain: []cli.ValueSource{
					cli.EnvVar("DONAUKURIER_PASSWORD"),
				},
			},
		},
	},
	Commands: []*cli.Command{
		{
			Name:  "epub",
			Usage: "download one issue as a self-contained article EPUB (no Calibre import)",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "date", Usage: "publication date YYYY-MM-DD; defaults to newest issue"},
				&cli.StringFlag{Name: "output", Value: "donaukurier.epub", Usage: "output file (must not already exist)"},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				d := newDonaukurier(cmd)
				issues, err := d.ListIssues(donaukurier.HILPOLTSTEINER_KURIER)
				if err != nil {
					return err
				}
				for _, issue := range issues {
					if date := cmd.String("date"); date != "" && issue.PublishingDate.String() != date {
						continue
					}
					path := cmd.String("output")
					f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
					if err != nil {
						return err
					}
					err = d.DownloadEPUB(issue, f)
					closeErr := f.Close()
					if err != nil {
						_ = os.Remove(path)
						return err
					}
					if closeErr != nil {
						_ = os.Remove(path)
						return closeErr
					}
					slog.Info("Created article EPUB", "path", path, "date", issue.PublishingDate)
					return nil
				}
				return fmt.Errorf("no matching issue available")
			},
		},
		{
			Name:  "list",
			Usage: "list issues from donaukurier",
			Action: func(ctx context.Context, cmd *cli.Command) error {
				d := newDonaukurier(cmd)

				issues, err := d.ListIssues(donaukurier.HILPOLTSTEINER_KURIER)
				if err != nil {
					return err
				}

				slog.Info("Found issues", "count", len(issues))
				for _, issue := range issues {
					slog.Info("Issue", "date", issue.PublishingDate, "title", issue.Title)
				}

				return nil
			},
		},
		{
			Name:  "download",
			Usage: "download issues from donaukurier",
			Flags: []cli.Flag{
				&cli.IntFlag{
					Name:  "max-issues",
					Value: 31,
					Usage: "maximum number of issues to download, 0 for all",
				},
				&cli.BoolFlag{
					Name:  "add-to-calibredb",
					Value: false,
					Usage: "add downloaded issues to calibredb",
				},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				d := newDonaukurier(cmd)

				issues, err := d.ListIssues(donaukurier.HILPOLTSTEINER_KURIER)
				if err != nil {
					return err
				}

				var db *calibredb.CalibreDB
				if cmd.Bool("add-to-calibredb") {
					db = newDB(cmd)
				}

				count := 0
				maxIssues := cmd.Int("max-issues")
				for _, issue := range issues {
					if err := downloadDonaukurier(d, issue, db); err != nil {
						return err
					}
					count++
					if count >= maxIssues && maxIssues != 0 {
						break
					}
				}

				return nil
			},
		},
		{
			Name:  "sync",
			Usage: "import missing Donaukurier issues as EPUBs, preserving existing PDFs",
			Flags: []cli.Flag{
				&cli.BoolFlag{Name: "dry-run", Usage: "list missing issues without downloading or importing"},
				&cli.IntFlag{
					Name:  "max-issues",
					Value: 31,
					Usage: "maximum number of issues to download, 0 for all",
				},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				d := newDonaukurier(cmd)
				issues, err := d.ListIssues(donaukurier.HILPOLTSTEINER_KURIER)
				if err != nil {
					return err
				}

				if len(issues) == 0 {
					return errors.New("no issues found")
				}

				db := newDB(cmd)
				existingDates, err := db.NewspaperDates(issues[0].Title)
				if err != nil {
					return err
				}

				count := 0
				maxIssues := cmd.Int("max-issues")
				for _, issue := range issues {
					if existingDates[issue.PublishingDate.String()] {
						continue
					}

					if cmd.Bool("dry-run") {
						slog.Info("Would import EPUB issue", "date", issue.PublishingDate)
					} else if err := downloadDonaukurier(d, issue, db); err != nil {
						return err
					}

					existingDates[issue.PublishingDate.String()] = true
					count++
					if count >= maxIssues && maxIssues != 0 {
						break
					}
				}
				return nil
			},
		},
	},
}
