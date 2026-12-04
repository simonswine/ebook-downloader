package donaukurier

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/simonswine/ebook-downloader/meta"
	xhtml "golang.org/x/net/html"
)

type epubItem struct {
	ContentType                                                       string
	ContentItemId                                                     int
	Title, SubTitle, SupTitle, Author, Introduction, HtmlText, Byline string
}
type epubArticle struct {
	ContentID   int
	Category    string
	PageNumber  int
	ContentItem []epubItem
}
type epubContent struct{ Content []epubArticle }
type downloadCredentials struct{ JsonPattern, ImagePattern, PreviewPattern string }

// DownloadEPUB creates a self-contained, reflowable article edition. It does not
// reproduce advertisements, puzzles, or other content available only on pages.
func (d *Donaukurier) DownloadEPUB(info *meta.Info, out io.Writer) error {
	cpID, ok := info.Annotations[AnnotationContentPackageID].(int)
	if !ok || cpID == 0 {
		return fmt.Errorf("content package ID missing")
	}
	if err := d.login(); err != nil {
		return err
	}
	pubID, err := d.getPublicationID(cpID)
	if err != nil {
		return err
	}
	var rd requestDownloadResponse
	if err = d.apiGet(fmt.Sprintf("/Session/SessionService.svc/json/RequestDownload/%d/%d/%d/%d/0/Subscription", d.userID, d.sessionID, d.subscriptionID, cpID), &rd); err != nil {
		return err
	}
	if !isSuccess(rd.Status) {
		return fmt.Errorf("download authorization failed: %s", rd.Status)
	}
	var creds downloadCredentials
	if err = d.apiGet(fmt.Sprintf("/GetDownloadCredentials/%d/%d/%d", d.userID, d.sessionID, rd.DownloadID), &creds); err != nil {
		return fmt.Errorf("download credentials: %w", err)
	}
	if !strings.Contains(creds.JsonPattern, "%JSON_NAME%") {
		return fmt.Errorf("missing JSON URL pattern")
	}
	raw, err := d.epubAsset(strings.ReplaceAll(creds.JsonPattern, "%JSON_NAME%", fmt.Sprintf("GetPublicationContentItems-%d", pubID)), 16<<20)
	if err != nil {
		return err
	}
	var content epubContent
	if err = json.Unmarshal(raw, &content); err != nil {
		return err
	}
	if len(content.Content) == 0 {
		return fmt.Errorf("no articles in publication")
	}
	pagesRaw, err := d.epubAsset(strings.ReplaceAll(creds.JsonPattern, "%JSON_NAME%", fmt.Sprintf("GetPublicationPages-%d", pubID)), 4<<20)
	if err != nil {
		return err
	}
	var pages struct {
		Page []struct {
			PublicationPageID, PageNumber int
			PagePositionType              string
		}
	}
	if err := json.Unmarshal(pagesRaw, &pages); err != nil {
		return err
	}
	frontID := 0
	for _, p := range pages.Page {
		if p.PageNumber == 1 {
			frontID = p.PublicationPageID
			break
		}
	}
	if frontID == 0 || !strings.Contains(creds.PreviewPattern, "%PUBPAGE_ID%") {
		return fmt.Errorf("front-page preview unavailable")
	}
	coverURL := strings.ReplaceAll(creds.PreviewPattern, "%PUBPAGE_ID%", strconv.Itoa(frontID))
	coverURL = strings.ReplaceAll(coverURL, "%SIZENAME%", "XLARGE")
	cover, err := d.epubAsset(coverURL, 32<<20)
	if err != nil {
		return fmt.Errorf("front-page preview: %w", err)
	}
	if !bytes.HasPrefix(cover, []byte{0xff, 0xd8, 0xff}) {
		return fmt.Errorf("front-page preview is not JPEG")
	}
	return writeEPUB(out, info, cpID, pubID, content, cover, func(id int) ([]byte, error) {
		if !strings.Contains(creds.ImagePattern, "%IMAGE_ID%") {
			return nil, fmt.Errorf("missing image URL pattern")
		}
		u := strings.ReplaceAll(creds.ImagePattern, "%IMAGE_ID%", strconv.Itoa(id))
		u = strings.ReplaceAll(u, "%SIZENAME%", "XLARGE")
		return d.epubAsset(u, 32<<20)
	})
}

func (d *Donaukurier) epubAsset(u string, limit int64) ([]byte, error) {
	parsed, err := url.Parse(u)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() != "mgb-dk-production-cdn.twipecloud.net" {
		return nil, fmt.Errorf("unexpected CDN URL")
	}
	resp, err := d.httpClient.Get(u)
	if err != nil {
		return nil, fmt.Errorf("CDN request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CDN HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("CDN asset exceeds size limit")
	}
	return b, nil
}

func esc(s string) string { return html.EscapeString(s) }

// Convert publisher HTML to a small XHTML subset; never embed scripts, remote
// resources, event handlers, or publisher-supplied attributes.
func articleHTML(s string) string {
	nodes, err := xhtml.Parse(strings.NewReader("<html><body>" + s + "</body></html>"))
	if err != nil {
		return esc(s)
	}
	var b strings.Builder
	allowed := map[string]bool{"p": true, "br": true, "strong": true, "b": true, "em": true, "i": true, "h2": true, "h3": true, "ul": true, "ol": true, "li": true, "blockquote": true, "sup": true, "sub": true}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			b.WriteString(esc(n.Data))
			return
		}
		if n.Type == xhtml.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "iframe") {
			return
		}
		tag := n.Type == xhtml.ElementNode && allowed[n.Data]
		if tag {
			if n.Data == "br" {
				b.WriteString("<br/>")
				return
			}
			b.WriteString("<" + n.Data + ">")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if tag {
			b.WriteString("</" + n.Data + ">")
		}
	}
	walk(nodes)
	return b.String()
}
func plain(s string) string {
	doc, _ := xhtml.Parse(strings.NewReader(s))
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(b.String())
}

var pageReference = regexp.MustCompile(`\bSeite[\s\x{00a0}]+([0-9]+)\b`)

// Link only text nodes in sanitized XHTML, never markup or attributes. References
// to pages without articles remain plain text.
func linkPageReferences(fragment string, targets map[int]string, current string) string {
	tokens := xhtml.NewTokenizer(strings.NewReader(fragment))
	var out strings.Builder
	for {
		kind := tokens.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		if kind != xhtml.TextToken {
			out.Write(tokens.Raw())
			continue
		}
		value := string(tokens.Text())
		start := 0
		for _, match := range pageReference.FindAllStringSubmatchIndex(value, -1) {
			out.WriteString(esc(value[start:match[0]]))
			label := esc(value[match[0]:match[1]])
			number, _ := strconv.Atoi(value[match[2]:match[3]])
			if target := targets[number]; target != "" && target != current {
				out.WriteString(`<a href="` + esc(target) + `">` + label + `</a>`)
			} else {
				out.WriteString(label)
			}
			start = match[1]
		}
		out.WriteString(esc(value[start:]))
	}
	return out.String()
}

func writeEPUB(out io.Writer, info *meta.Info, cpID, pubID int, content epubContent, cover []byte, image func(int) ([]byte, error)) error {
	z := zip.NewWriter(out)
	add := func(name string, b []byte, stored bool) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if stored {
			h.Method = zip.Store
		}
		w, e := z.CreateHeader(h)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	put := func(n, s string) error { return add(n, []byte(s), false) }
	if err := add("mimetype", []byte("application/epub+zip"), true); err != nil {
		return err
	}
	if err := put("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="EPUB/package.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`); err != nil {
		return err
	}
	title := info.Title + " vom " + info.PublishingDate.Format("02.01.2006")
	page := func(t, body string) string {
		return `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="de" xml:lang="de"><head><title>` + esc(t) + `</title><link rel="stylesheet" type="text/css" href="style.css"/></head><body>` + body + `</body></html>`
	}
	manifest := `<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="intro" href="intro.xhtml" media-type="application/xhtml+xml"/><item id="style" href="style.css" media-type="text/css"/>`
	spine := `<itemref idref="cover-page"/><itemref idref="intro"/>`
	toc := `<li><a href="cover.xhtml">Titelseite</a></li><li><a href="intro.xhtml">Über diese Ausgabe</a></li>`
	manifest += `<item id="cover-image" href="cover.jpg" media-type="image/jpeg" properties="cover-image"/><item id="cover-page" href="cover.xhtml" media-type="application/xhtml+xml"/>`
	if err := add("EPUB/cover.jpg", cover, false); err != nil {
		return err
	}
	if err := put("EPUB/cover.xhtml", page("Titelseite", `<section epub:type="cover"><img src="cover.jpg" alt="`+esc(title)+` — Titelseite"/></section>`)); err != nil {
		return err
	}
	if err := put("EPUB/style.css", `body{font-family:serif;line-height:1.4}img{max-width:100%;height:auto}figure{margin:1em 0}figcaption,.source{font-size:.85em}h1,h2{break-after:avoid}`); err != nil {
		return err
	}
	if err := put("EPUB/intro.xhtml", page(title, "<h1>"+esc(title)+"</h1><p>Reflowable Artikelausgabe. Anzeigen, Rätsel, Fernsehprogramme und andere reine Seiteninhalte können fehlen. Die ursprüngliche Zeitungsanordnung wird nicht nachgebildet.</p>")); err != nil {
		return err
	}
	sort.SliceStable(content.Content, func(i, j int) bool { return content.Content[i].PageNumber < content.Content[j].PageNumber })
	pageTargets := map[int]string{}
	for index, a := range content.Content {
		if pageTargets[a.PageNumber] == "" {
			pageTargets[a.PageNumber] = fmt.Sprintf("article-%d.xhtml", index+1)
		}
	}
	images := map[int]bool{}
	for index, a := range content.Content {
		name := fmt.Sprintf("article-%d.xhtml", index+1)
		id := fmt.Sprintf("a%d", index+1)
		heading := ""
		for _, it := range a.ContentItem {
			if it.ContentType == "text/xml" && plain(it.Title) != "" {
				heading = plain(it.Title)
				break
			}
		}
		if heading == "" {
			heading = fmt.Sprintf("Seite %d — Artikel %d", a.PageNumber, index+1)
		}
		matchedTargets := articlePageTargets(a, content.Content, pageTargets)
		headingHTML := esc(heading)
		// A front-page teaser's title follows its first explicit page reference.
		// Keep ordinary article headings unlinked to avoid implying a semantic
		// match between unrelated articles sharing a page.
		if a.PageNumber == 1 {
			for _, it := range a.ContentItem {
				if it.ContentType != "text/xml" {
					continue
				}
				match := pageReference.FindStringSubmatch(plain(it.HtmlText))
				if len(match) == 2 {
					number, _ := strconv.Atoi(match[1])
					if target := matchedTargets[number]; target != "" && target != name {
						headingHTML = `<a href="` + esc(target) + `">` + esc(heading) + `</a>`
					}
					break
				}
			}
		}
		body := "<h1>" + headingHTML + "</h1><p class=\"source\">" + esc(a.Category) + fmt.Sprintf(" · Seite %d</p>", a.PageNumber)
		for _, it := range a.ContentItem {
			switch it.ContentType {
			case "text/xml":
				if plain(it.Title) != "" && plain(it.Title) != heading {
					body += "<h2>" + articleHTML(it.Title) + "</h2>"
				}
				for _, s := range []string{it.SupTitle, it.SubTitle, it.Author, it.Introduction} {
					if s != "" {
						body += "<p>" + articleHTML(s) + "</p>"
					}
				}
				body += "<div>" + linkPageReferences(articleHTML(it.HtmlText), matchedTargets, name) + "</div>"
			case "image/jpeg":
				imageName := fmt.Sprintf("image-%d.jpg", it.ContentItemId)
				if !images[it.ContentItemId] {
					b, err := image(it.ContentItemId)
					if err != nil {
						return fmt.Errorf("image %d: %w", it.ContentItemId, err)
					}
					if !bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
						return fmt.Errorf("image %d is not JPEG", it.ContentItemId)
					}
					if err = add("EPUB/"+imageName, b, false); err != nil {
						return err
					}
					manifest += fmt.Sprintf(`<item id="img%d" href="%s" media-type="image/jpeg"/>`, it.ContentItemId, imageName)
					images[it.ContentItemId] = true
				}
				body += `<figure><img src="` + imageName + `" alt="` + esc(plain(it.Title)) + `"/><figcaption>` + articleHTML(it.HtmlText) + " " + articleHTML(it.Byline) + `</figcaption></figure>`
			}
		}
		if err := put("EPUB/"+name, page(heading, body)); err != nil {
			return err
		}
		manifest += fmt.Sprintf(`<item id="%s" href="%s" media-type="application/xhtml+xml"/>`, id, name)
		spine += `<itemref idref="` + id + `"/>`
		toc += `<li><a href="` + name + `">` + esc(fmt.Sprintf("%s · S. %d · %s", a.Category, a.PageNumber, heading)) + `</a></li>`
	}
	if err := put("EPUB/nav.xhtml", page("Inhalt", `<nav epub:type="toc"><h1>Inhalt</h1><ol>`+toc+`</ol></nav>`)); err != nil {
		return err
	}
	opf := `<?xml version="1.0" encoding="UTF-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="bookid">` + fmt.Sprintf("urn:donaukurier:%d:%d", cpID, pubID) + `</dc:identifier><dc:title>` + esc(title) + `</dc:title><dc:language>de</dc:language><dc:creator>Donaukurier GmbH</dc:creator><dc:publisher>Donaukurier GmbH</dc:publisher><dc:subject>Newspaper</dc:subject><meta name="cover" content="cover-image"/><dc:date>` + info.PublishingDate.String() + `</dc:date><meta property="dcterms:modified">` + time.Now().UTC().Format("2006-01-02T15:04:05Z") + `</meta></metadata><manifest>` + manifest + `</manifest><spine>` + spine + `</spine></package>`
	if err := put("EPUB/package.opf", opf); err != nil {
		return err
	}
	return z.Close()
}
