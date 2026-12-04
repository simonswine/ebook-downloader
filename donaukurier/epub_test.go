package donaukurier

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/simonswine/ebook-downloader/meta"
	"github.com/stretchr/testify/require"
)

func TestArticleHTML(t *testing.T) {
	got := articleHTML(`<p onclick="bad()">A &amp; B<br><strong>bold</strong><script>bad()</script><img src="https://example.com/x"/></p>`)
	require.Equal(t, `<p>A &amp; B<br/><strong>bold</strong></p>`, got)
}
func TestLinkPageReferences(t *testing.T) {
	targets := map[int]string{19: "article-100.xhtml", 1: "article-1.xhtml"}
	require.Equal(t, `<p>A &amp; B <a href="article-100.xhtml">Seite 19</a><br/>Seite 99</p>`, linkPageReferences(`<p>A &amp; B Seite 19<br/>Seite 99</p>`, targets, "article-1.xhtml"))
	require.Equal(t, `Seite 1`, linkPageReferences(`Seite 1`, targets, "article-1.xhtml"))
	require.Equal(t, `<a href="article-100.xhtml">Seite 19</a>`, linkPageReferences(`Seite 19`, targets, "article-1.xhtml"))
}

func TestWriteEPUB(t *testing.T) {
	var b bytes.Buffer
	info := &meta.Info{Title: "Test & Zeitung", PublishingDate: meta.PublishingDate(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))}
	c := epubContent{Content: []epubArticle{{ContentID: 1, PageNumber: 2, Category: "Lokales", ContentItem: []epubItem{{ContentType: "text/xml", Title: "News & more", HtmlText: "<p>Hello<br>world</p>"}, {ContentType: "image/jpeg", ContentItemId: 7}}}, {ContentID: 2, PageNumber: 1, ContentItem: []epubItem{{ContentType: "text/xml", Title: "First"}, {ContentType: "image/jpeg", ContentItemId: 7}}}}}
	calls := 0
	require.NoError(t, writeEPUB(&b, info, 1, 2, c, []byte{0xff, 0xd8, 0xff, 0xd9}, func(id int) ([]byte, error) { calls++; return []byte{0xff, 0xd8, 0xff, 0xd9}, nil }))
	require.Equal(t, 1, calls)
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	require.NoError(t, err)
	require.Equal(t, "mimetype", z.File[0].Name)
	require.Equal(t, uint16(zip.Store), z.File[0].Method)
	for _, f := range z.File {
		r, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".xhtml") || strings.HasSuffix(f.Name, ".opf") {
			decoder := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err = decoder.Token()
				if err == io.EOF {
					break
				}
				require.NoError(t, err, f.Name)
			}
		}
		if f.Name == "EPUB/package.opf" {
			require.Contains(t, string(data), `properties="cover-image"`)
			require.Contains(t, string(data), `Test &amp; Zeitung vom 02.12.2026`)
			require.Contains(t, string(data), `<dc:creator>Donaukurier GmbH</dc:creator>`)
			require.Contains(t, string(data), `<dc:publisher>Donaukurier GmbH</dc:publisher>`)
			require.Contains(t, string(data), `<dc:subject>Newspaper</dc:subject>`)
			require.Contains(t, string(data), `<spine><itemref idref="cover-page"/>`)
		}
		if f.Name == "EPUB/cover.xhtml" {
			require.Contains(t, string(data), `src="cover.jpg"`)
		}
		if f.Name == "EPUB/article-1.xhtml" {
			require.Contains(t, string(data), "First")
		}
	}
}
