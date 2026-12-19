package validate

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"gaus/api/internal/model"
)

var figureRe = regexp.MustCompile(`^!\[(.*)\]\(media:([0-9a-fA-F-]{36})\)$`)

// ParseArticleMarkup turns the admin textarea into blocks. Blocks are separated by blank lines:
//
//	## Heading        → h2
//	- a / - b         → list (lines starting with "- ")
//	1. a / 2. b       → ordered list
//	> text            → tip
//	![caption](media:UUID) → figure (Media is filled later by the store from Media.ID in MediaRefs)
//	anything else     → paragraph
//
// Figure blocks carry the media id in Text until resolved.
func ParseArticleMarkup(src string) []model.ArticleBlock {
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	var out []model.ArticleBlock
	for _, chunk := range regexp.MustCompile(`\n\s*\n`).Split(src, -1) {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		lines := strings.Split(chunk, "\n")
		first := strings.TrimSpace(lines[0])
		switch {
		case strings.HasPrefix(first, "## "):
			out = append(out, model.ArticleBlock{Type: "h2", Text: strings.TrimSpace(first[3:])})
			if rest := strings.TrimSpace(strings.Join(lines[1:], "\n")); rest != "" {
				out = append(out, ParseArticleMarkup(rest)...)
			}
		case strings.HasPrefix(first, "- "):
			var items []string
			for _, l := range lines {
				if t := strings.TrimSpace(l); strings.HasPrefix(t, "- ") {
					items = append(items, strings.TrimSpace(t[2:]))
				} else if t != "" && len(items) > 0 {
					items[len(items)-1] += " " + t
				}
			}
			out = append(out, model.ArticleBlock{Type: "list", Items: items})
		case regexp.MustCompile(`^\d+\. `).MatchString(first):
			var items []string
			re := regexp.MustCompile(`^\d+\. `)
			for _, l := range lines {
				if t := strings.TrimSpace(l); re.MatchString(t) {
					items = append(items, strings.TrimSpace(re.ReplaceAllString(t, "")))
				} else if t != "" && len(items) > 0 {
					items[len(items)-1] += " " + t
				}
			}
			out = append(out, model.ArticleBlock{Type: "list", Items: items, Ordered: true})
		case strings.HasPrefix(first, "> "):
			var parts []string
			for _, l := range lines {
				parts = append(parts, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), ">")))
			}
			out = append(out, model.ArticleBlock{Type: "tip", Text: strings.Join(parts, " ")})
		case figureRe.MatchString(first):
			m := figureRe.FindStringSubmatch(first)
			b := model.ArticleBlock{Type: "figure", Text: strings.ToLower(m[2])}
			if c := strings.TrimSpace(m[1]); c != "" {
				b.Caption = &c
			}
			out = append(out, b)
		default:
			out = append(out, model.ArticleBlock{Type: "p", Text: strings.Join(strings.Fields(strings.Join(lines, " ")), " ")})
		}
	}
	return out
}

// ArticleMarkup is the inverse of ParseArticleMarkup, used to fill the admin textarea.
func ArticleMarkup(blocks []model.ArticleBlock) string {
	var parts []string
	for _, b := range blocks {
		switch b.Type {
		case "h2":
			parts = append(parts, "## "+b.Text)
		case "tip":
			parts = append(parts, "> "+b.Text)
		case "list":
			var l []string
			for i, it := range b.Items {
				if b.Ordered {
					l = append(l, itoa(i+1)+". "+it)
				} else {
					l = append(l, "- "+it)
				}
			}
			parts = append(parts, strings.Join(l, "\n"))
		case "figure":
			c := ""
			if b.Caption != nil {
				c = *b.Caption
			}
			id := b.Text
			if b.Media != nil {
				id = b.Media.ID
			}
			parts = append(parts, "!["+c+"](media:"+id+")")
		default:
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func itoa(n int) string { return strconvItoa(n) }

// ReadingMinutes estimates reading time at ~180 words per minute, minimum 1.
func ReadingMinutes(blocks []model.ArticleBlock) int {
	words := 0
	for _, b := range blocks {
		words += len(strings.Fields(b.Text))
		for _, it := range b.Items {
			words += len(strings.Fields(it))
		}
	}
	m := (words + 179) / 180
	if m < 1 {
		m = 1
	}
	return m
}

func RuneLen(s string) int { return utf8.RuneCountInString(s) }
