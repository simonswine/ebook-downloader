package donaukurier

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func matchingArticle(id, page int, title, text string) epubArticle {
	return epubArticle{ContentID: id, PageNumber: page, ContentItem: []epubItem{{ContentType: "text/xml", Title: title, HtmlText: text}}}
}
func TestArticlePageTargets(t *testing.T) {
	source := matchingArticle(1, 1, "Sammelalbum der Jugend", "Thalmässing Fußballvereine Eysölden Offenbau Zell Rewe Stickeralbum Seite 19")
	articles := []epubArticle{source, matchingArticle(2, 19, "Gottesdienst", "Kirche Advent Musik Sonntag"), matchingArticle(3, 19, "Jeder Spieler im Sammelalbum", "Thalmässing Eysölden Offenbau Zell Rewe Stickeralbum Fußballvereine"), matchingArticle(4, 20, "Sammelalbum der Jugend", "Thalmässing Eysölden Offenbau")}
	fallback := map[int]string{19: "article-2.xhtml"}
	require.Equal(t, "article-3.xhtml", articlePageTargets(source, articles, fallback)[19])
	require.Equal(t, "article-2.xhtml", fallback[19], "must not mutate shared fallbacks")
	articles[2] = matchingArticle(3, 19, "Andere Nachricht", "Unverwandter Inhalt ohne passende Begriffe")
	require.Equal(t, "article-2.xhtml", articlePageTargets(source, articles, fallback)[19])
	articles[1] = matchingArticle(2, 19, "Identisch", "Thalmässing Eysölden Offenbau Zell Rewe Stickeralbum")
	articles[2] = matchingArticle(3, 19, "Identisch", "Thalmässing Eysölden Offenbau Zell Rewe Stickeralbum")
	require.Equal(t, "article-2.xhtml", articlePageTargets(source, articles, fallback)[19], "ambiguous matches use fallback")
}
