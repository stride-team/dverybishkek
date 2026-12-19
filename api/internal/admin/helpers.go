package admin

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gaus/api/internal/auth"
	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

func verifyPassword(p, h string) bool { return auth.Verify(p, h) }
func dummyVerify(p string)            { auth.DummyVerify(p) }

func (a *Admin) funcs() template.FuncMap {
	return template.FuncMap{
		"deref": func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		},
		"derefInt": func(p *int) string {
			if p == nil {
				return ""
			}
			return strconv.Itoa(*p)
		},
		"price": func(p *int64) string {
			if p == nil {
				return ""
			}
			return strconv.FormatInt(*p, 10)
		},
		"join":  func(s []string, sep string) string { return strings.Join(s, sep) },
		"lines": func(s []string) string { return strings.Join(s, "\n") },
		"paras": func(s []string) string { return strings.Join(s, "\n\n") },
		"has": func(list []string, v string) bool {
			for _, x := range list {
				if x == v {
					return true
				}
			}
			return false
		},
		"statusRu": func(s string) string {
			switch s {
			case "draft":
				return "Черновик"
			case "published":
				return "Опубликовано"
			case "archived":
				return "В архиве"
			case "new":
				return "Новая"
			case "in_progress":
				return "В работе"
			case "done":
				return "Готово"
			case "spam":
				return "Спам"
			}
			return s
		},
		"kindRu": func(s string) string {
			switch s {
			case "calc":
				return "Расчёт"
			case "help":
				return "Помощь с размерами"
			case "similar":
				return "Похожая модель"
			case "callback":
				return "Звонок"
			}
			return s
		},
		"purposeRu": func(s string) string {
			switch s {
			case "apartment":
				return "Квартира"
			case "house":
				return "Дом"
			case "other":
				return "Другое"
			}
			return s
		},
		"date":     func(t time.Time) string { return t.In(bishkek).Format("02.01.2006 15:04") },
		"dateOnly": func(t time.Time) string { return t.In(bishkek).Format("2006-01-02") },
		"thumb":    thumb,
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i
			}
			return out
		},
		"add": func(a, b int) int { return a + b },
		"dict3": func(name, cur string, opts []store.MediaOption) map[string]any {
			return map[string]any{"Name": name, "Cur": cur, "Opts": opts}
		},
		"errOf": func(m map[string]string, k string) string { return m[k] },
		"frame": func(f *model.Frame, which string) string {
			if f == nil {
				return ""
			}
			var v float64
			switch which {
			case "x":
				v = f.X
			case "y":
				v = f.Y
			case "w":
				v = f.W
			case "h":
				v = f.H
			}
			return strconv.FormatFloat(v, 'f', -1, 64)
		},
		"fmtSom": func(n int64) string {
			s := strconv.FormatInt(n, 10)
			var out []string
			for len(s) > 3 {
				out = append([]string{s[len(s)-3:]}, out...)
				s = s[:len(s)-3]
			}
			out = append([]string{s}, out...)
			return strings.Join(out, "\u00a0")
		},
	}
}

var bishkek = func() *time.Location {
	l, err := time.LoadLocation("Asia/Bishkek")
	if err != nil {
		return time.FixedZone("Bishkek", 6*3600)
	}
	return l
}()

// thumb picks the smallest webp variant that is at least 320 px wide.
func thumb(x any) string {
	var m *model.Media
	switch v := x.(type) {
	case *model.Media:
		m = v
	case model.Media:
		m = &v
	}
	if m == nil {
		return ""
	}
	best := m.Src
	bw := 1 << 30
	for _, v := range m.Variants {
		if v.Format == "webp" && v.Width >= 320 && v.Width < bw {
			best, bw = v.URL, v.Width
		}
	}
	return best
}

// ---------- form helpers

func fv(r *http.Request, k string) string { return strings.TrimSpace(r.PostFormValue(k)) }

func col(r *http.Request, k string) []string { return r.PostForm[k] }

func at(s []string, i int) string {
	if i < len(s) {
		return strings.TrimSpace(s[i])
	}
	return ""
}

func optStr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func atoiDef(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func optInt(s string) (*int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil, false
	}
	return &n, true
}

func lineList(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func paraList(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, p := range strings.Split(s, "\n\n") {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseFloat(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
	return f, err == nil
}

// frameFromForm reads four fields (0..1). All empty → nil.
func frameFromForm(x, y, w, h string) (*model.Frame, bool) {
	if strings.TrimSpace(x+y+w+h) == "" {
		return nil, true
	}
	var v [4]float64
	for i, s := range []string{x, y, w, h} {
		f, ok := parseFloat(s)
		if !ok || f < 0 || f > 1 {
			return nil, false
		}
		v[i] = f
	}
	if v[2] <= 0 || v[3] <= 0 || v[0]+v[2] > 1.0001 || v[1]+v[3] > 1.0001 {
		return nil, false
	}
	return &model.Frame{X: v[0], Y: v[1], W: v[2], H: v[3]}, true
}

func orNilMedia(s string) *string { return optStr(s) }

var _ = fmt.Sprintf

func parseArticle(src string) []model.ArticleBlock { return validate.ParseArticleMarkup(src) }
func articleMarkup(b []model.ArticleBlock) string  { return validate.ArticleMarkup(b) }
