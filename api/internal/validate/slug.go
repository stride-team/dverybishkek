package validate

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ReservedCatalogSlugs are routes under /catalog/ that can never be a product or category.
var ReservedCatalogSlugs = map[string]bool{"page": true, "sravnenie": true, "izbrannoe": true, "bronirovannye": true}

func CheckSlug(s string) error {
	if len(s) < 2 || len(s) > 80 || !slugRe.MatchString(s) {
		return errors.New("Адрес: латиница, цифры и дефисы, 2–80 символов")
	}
	return nil
}

// CheckCatalogSlug additionally rejects the reserved words.
func CheckCatalogSlug(s string) error {
	if err := CheckSlug(s); err != nil {
		return err
	}
	if ReservedCatalogSlugs[s] {
		return errors.New("Этот адрес зарезервирован")
	}
	return nil
}

var translit = map[rune]string{'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "j", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "c", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya"}

// Slugify transliterates Russian text into a URL slug.
func Slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			if t, ok := translit[r]; ok {
				b.WriteString(t)
			} else {
				b.WriteByte('-')
			}
		}
	}
	out := strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(b.String(), "-"), "-")
	if len(out) > 80 {
		out = strings.Trim(out[:80], "-")
	}
	return out
}

func strconvItoa(n int) string { return strconv.Itoa(n) }
