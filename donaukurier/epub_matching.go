package donaukurier

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

var articleWord = regexp.MustCompile(`[\p{L}\p{N}]+`)

func matchingWords(s string) map[string]bool {
	words := map[string]bool{}
	for _, w := range articleWord.FindAllString(strings.ToLower(plain(s)), -1) {
		if len([]rune(w)) >= 4 && !strings.Contains("|dieser|diese|dieses|einer|eine|einen|einem|eines|auch|sich|nicht|noch|aber|werden|wurde|wird|haben|hatte|sind|sein|seine|ihre|ihren|ihrem|ihres|über|unter|durch|nach|beim|dass|dann|mehr|schon|seite|", "|"+w+"|") {
			words[w] = true
		}
	}
	return words
}

func articleText(a epubArticle) (title, text string) {
	for _, it := range a.ContentItem {
		if it.ContentType != "text/xml" {
			continue
		}
		title += " " + plain(it.Title)
		text += " " + plain(it.Title) + " " + plain(it.SubTitle) + " " + plain(it.Introduction) + " " + plain(it.HtmlText)
	}
	return strings.TrimSpace(title), text
}

// Targets are resolved independently for each source article and referenced page.
// Weighted query overlap favors distinctive words without rewarding long target
// articles merely for containing many words. Weak or ambiguous results retain
// the first-article-on-page fallback.
func articlePageTargets(source epubArticle, articles []epubArticle, fallback map[int]string) map[int]string {
	targets := make(map[int]string, len(fallback))
	for p, target := range fallback {
		targets[p] = target
	}
	title, text := articleText(source)
	query := matchingWords(text)
	titleWords := matchingWords(title)
	refs := map[int]bool{}
	for _, it := range source.ContentItem {
		if it.ContentType != "text/xml" {
			continue
		}
		for _, match := range pageReference.FindAllStringSubmatch(plain(it.HtmlText), -1) {
			var page int
			fmt.Sscanf(match[1], "%d", &page)
			refs[page] = true
		}
	}
	for page := range refs {
		type candidate struct {
			index int
			title string
			words map[string]bool
		}
		var candidates []candidate
		frequency := map[string]int{}
		for index, a := range articles {
			if a.PageNumber != page || a.ContentID == source.ContentID {
				continue
			}
			ct, body := articleText(a)
			words := matchingWords(body)
			candidates = append(candidates, candidate{index, ct, words})
			for w := range words {
				frequency[w]++
			}
		}
		best, second := 0.0, 0.0
		bestIndex := -1
		bestShared := 0
		for _, c := range candidates {
			score, total := 0.0, 0.0
			shared := 0
			for w := range query {
				weight := 1 + math.Log(float64(len(candidates)+1)/float64(frequency[w]+1))
				if titleWords[w] {
					weight *= 2
				}
				total += weight
				if c.words[w] {
					score += weight
					shared++
				}
			}
			if total > 0 {
				score /= total
			}
			if strings.EqualFold(c.title, title) && title != "" {
				score = 2
			}
			if score > best {
				second = best
				best = score
				bestIndex = c.index
				bestShared = shared
			} else if score > second {
				second = score
			}
		}
		if bestIndex >= 0 && ((best >= 0.15 && bestShared >= 3 && best-second >= 0.05 && best >= second*1.15) || (best == 2 && second < 2)) {
			targets[page] = fmt.Sprintf("article-%d.xhtml", bestIndex+1)
		}
	}
	return targets
}
