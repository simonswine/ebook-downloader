# Donaukurier article EPUB

Donaukurier downloads and sync now produce self-contained article EPUBs instead
of PDFs. Historical PDFs in Calibre are preserved.

```sh
export DONAUKURIER_USERNAME='...'
export DONAUKURIER_PASSWORD='...'
ebook-downloader donaukurier epub --date 2026-12-02 --output issue.epub
ebook-downloader donaukurier download --max-issues 2
ebook-downloader donaukurier sync --max-issues 2
```

The single-issue `epub` command refuses to overwrite an existing output. Omit
`--date` for the latest available issue. `download` supports the existing
`--add-to-calibredb` option; `sync` always imports missing issues into Calibre.
The existing global Calibre library option/environment variable still applies.

## Metadata and duplicate detection

Titles use `Hilpoltsteiner Kurier vom DD.MM.YYYY`, matching historical PDFs.
Author and publisher are `Donaukurier GmbH`, language German, tag `Newspaper`,
and publication date is the issue date. No invented series or printed issue
number is assigned.

Sync inventories all matching newspaper titles, independently of series and
file format. Dates are parsed from both historical `vom DD.MM.YYYY` titles and
prototype `— YYYY-MM-DD` titles. Explicit title dates avoid historical UTC/local
midnight differences. Existing PDFs count as existing issues and are not replaced.
Unknown title conventions are not treated as proof an issue exists. Sync fills
missing dates, including gaps before the latest issue, subject to `--max-issues`
(default 31; zero means all available). Overlapping manual sync runs should be
avoided; inventory plus import is not a transactional duplicate lock.

## Content

Authentication and RequestDownload yield fresh GetDownloadCredentials URL
patterns. Article HTML is reduced to a safe XHTML subset; associated JPEGs and
the front-page XLARGE preview are embedded. The front page is both the cover and
first reading page. Signed URLs and credentials are not stored in the ebook.

Article order follows newspaper pages, preserving JSON order within each page.
The flat table of contents includes category and page references. Page links and
front-page title links use title/text overlap against articles on the referenced
page, falling back to the first article for weak or ambiguous results. Missing
pages remain unlinked.

## Limitations

This is not a newspaper-layout reproduction. Page-only ads, puzzles, listings,
and some editorial content may be absent. Author portraits and interactive media
are not embedded. No OCR is used. The inspected package, publication, article,
and page metadata contain no printed issue-number field.

Unit tests and XML/archive checks pass; full EPUBCheck validation remains to do.
An opt-in live diagnostic is available with DONAUKURIER_MATCH_PREVIEW=1 and
`go test ./donaukurier -run TestLiveMatchingPreview -v`.
