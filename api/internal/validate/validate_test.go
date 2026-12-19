package validate

import (
	"strings"
	"testing"
	"time"

	"gaus/api/internal/model"
)

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"0551 75 45 43":       "+996551754543",
		"551754543":           "+996551754543",
		"996551754543":        "+996551754543",
		"+996 551 75 45 43":   "+996551754543",
		"+996 (551) 75-45-43": "+996551754543",
		"+7 999 123-45-67":    "+79991234567",
		"+1 415 555 2671":     "+14155552671",
	}
	for in, want := range ok {
		got, err := NormalizePhone(in)
		if err != nil || got != want {
			t.Errorf("%q → %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "12345", "+996 55 17", "0551 75 45 4", "+0 123 456 789", "551754543x", "++996551754543"} {
		if got, err := NormalizePhone(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestPrice(t *testing.T) {
	if p, err := ParsePrice(""); err != nil || p != nil {
		t.Fatal("empty price must be nil (по запросу)")
	}
	if p, err := ParsePrice(" 19 000 "); err != nil || *p != 19000 {
		t.Fatalf("19 000 → %v %v", p, err)
	}
	for _, bad := range []string{"0", "-5", "12.5", "abc", "1000000000"} {
		if _, err := ParsePrice(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	z := int64(0)
	if CheckPrice(&z) == nil {
		t.Fatal("0 must be rejected")
	}
}

func TestSlug(t *testing.T) {
	for _, s := range []string{"gran-g01", "a1", "dlya-doma"} {
		if CheckCatalogSlug(s) != nil {
			t.Errorf("%q rejected", s)
		}
	}
	for _, s := range []string{"", "a", "Gran", "gran_g01", "-gran", "gran-", "gran--g", "двери", "page", "sravnenie", "izbrannoe", "bronirovannye", strings.Repeat("a", 81)} {
		if CheckCatalogSlug(s) == nil {
			t.Errorf("%q accepted", s)
		}
	}
	if CheckSlug("page") != nil {
		t.Error("page is a valid non-catalog slug")
	}
	if got := Slugify("Грань G-01 — графит"); got != "gran-g-01-grafit" {
		t.Errorf("Slugify = %q", got)
	}
}

func TestPreviewToken(t *testing.T) {
	now := time.Now()
	tok := PreviewToken("secret-secret-secret", "product", "gran-g01", now)
	if !CheckPreviewToken("secret-secret-secret", "product", "gran-g01", tok, now.Add(59*time.Minute)) {
		t.Fatal("valid token rejected")
	}
	if CheckPreviewToken("secret-secret-secret", "product", "gran-g01", tok, now.Add(61*time.Minute)) {
		t.Fatal("expired token accepted")
	}
	if CheckPreviewToken("secret-secret-secret", "product", "other", tok, now) {
		t.Fatal("token for another slug accepted")
	}
	if CheckPreviewToken("secret-secret-secret", "service", "gran-g01", tok, now) {
		t.Fatal("token for another kind accepted")
	}
	if CheckPreviewToken("another-secret-secret", "product", "gran-g01", tok, now) {
		t.Fatal("token signed with another secret accepted")
	}
	for _, bad := range []string{"", "x", "1.2", "abc.def", tok + "0"} {
		if CheckPreviewToken("secret-secret-secret", "product", "gran-g01", bad, now) {
			t.Errorf("garbage %q accepted", bad)
		}
	}
}

func TestArticleMarkup(t *testing.T) {
	src := "Первый абзац\nпродолжение.\n\n## Подзаголовок\n\n- один\n- два\n\n1. раз\n2. два\n\n> Совет дня\n\n![Подпись](media:0F70416B-3E15-4788-163F-150F5B4435D6)\n\n![](media:0f70416b-3e15-4788-163f-150f5b4435d6)\n\n## Сразу\nтекст после заголовка"
	b := ParseArticleMarkup(src)
	want := []struct{ typ, text string }{{"p", "Первый абзац продолжение."}, {"h2", "Подзаголовок"}, {"list", ""}, {"list", ""}, {"tip", "Совет дня"}, {"figure", "0f70416b-3e15-4788-163f-150f5b4435d6"}, {"figure", "0f70416b-3e15-4788-163f-150f5b4435d6"}, {"h2", "Сразу"}, {"p", "текст после заголовка"}}
	if len(b) != len(want) {
		t.Fatalf("got %d blocks: %+v", len(b), b)
	}
	for i, w := range want {
		if b[i].Type != w.typ || b[i].Text != w.text {
			t.Errorf("block %d = %+v, want %v", i, b[i], w)
		}
	}
	if len(b[2].Items) != 2 || b[2].Ordered || !b[3].Ordered || b[3].Items[1] != "два" {
		t.Errorf("lists wrong: %+v %+v", b[2], b[3])
	}
	if b[5].Caption == nil || *b[5].Caption != "Подпись" || b[6].Caption != nil {
		t.Errorf("captions wrong: %+v %+v", b[5], b[6])
	}
	// round trip
	again := ParseArticleMarkup(ArticleMarkup(b))
	if len(again) != len(b) {
		t.Fatalf("round trip changed block count: %d vs %d", len(again), len(b))
	}
	for i := range b {
		if again[i].Type != b[i].Type || again[i].Text != b[i].Text {
			t.Errorf("round trip block %d: %+v vs %+v", i, again[i], b[i])
		}
	}
	if ReadingMinutes(nil) != 1 || ReadingMinutes([]model.ArticleBlock{{Type: "p", Text: strings.Repeat("слово ", 400)}}) != 3 {
		t.Error("reading minutes")
	}
}
