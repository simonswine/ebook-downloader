# Donaukurier article EPUB (prototype)

Generate a self-contained reflowable edition using the subscriber web reader's
article JSON and signed image URLs:

```sh
export DONAUKURIER_USERNAME='...'
export DONAUKURIER_PASSWORD='...'
ebook-downloader donaukurier epub --date 2026-12-02 --output issue.epub
```

Omit `--date` to select the newest available issue. The output must not already
exist. This command does not import into Calibre or modify the PDF sync flow.
Failed downloads remove the incomplete output.

The command authenticates normally, authorizes the content package with
`RequestDownload`, and obtains fresh URL patterns via `GetDownloadCredentials`.
It embeds the article text and associated JPEGs (reader `XLARGE` size), uses the
front-page `XLARGE` preview as both the cover image and first reading page, writes an
EPUB 3 navigation document, and identifies the edition by publication date.
Credentials and signed URLs are not stored in the ebook.

## Limitations

- This is an article edition, not a reproduction of the newspaper layout.
- Page-only advertisements, listings, puzzles, and some editorial content may
  be absent. There is no original-page image fallback.
- Articles are sorted by original page, preserving JSON order within each page.
  The table of contents includes category and page references but is flat.
- Associated JPEGs are included; author portraits, videos, advertising links,
  and interactive content are not embedded.
- Publisher HTML is reduced to a safe XHTML subset. Original styling, remote
  resources, links, scripts, and attributes are removed.
- No printed issue-number detection. The package list (including its Metadata),
  publication metadata, article JSON, and page list inspected for 2026-12-02
  expose no printed issue-number field. The date is available as PublicationDate.
  No OCR is used.
- XML/archive checks and unit tests are available; visual reader review and
  full EPUBCheck validation are still needed.

Live prototype: Hilpoltsteiner Kurier, 2026-12-02, publication 15018:
157 article groups, 93 JPEG images, approximately 41.7 MB.
