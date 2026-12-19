// Package validate holds pure input rules: phone, price, slug, article markup, preview tokens.
package validate

import (
	"errors"
	"regexp"
	"strings"
)

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// NormalizePhone returns +996XXXXXXXXX for Kyrgyz numbers or E.164 for other countries.
func NormalizePhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("Укажите телефон")
	}
	plus := strings.HasPrefix(raw, "+")
	var d strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case r == '+':
			if d.Len() > 0 || strings.Count(raw, "+") > 1 {
				return "", errors.New("Проверьте номер телефона")
			}
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.' || r == '\u00a0':
		default:
			return "", errors.New("Телефон содержит недопустимые символы")
		}
	}
	digits := d.String()
	bad := errors.New("Проверьте номер телефона")
	if !plus {
		switch {
		case len(digits) == 10 && digits[0] == '0': // 0551754543
			return "+996" + digits[1:], nil
		case len(digits) == 9 && digits[0] != '0': // 551754543
			return "+996" + digits, nil
		case len(digits) == 12 && strings.HasPrefix(digits, "996"):
			return "+" + digits, nil
		}
		return "", bad
	}
	n := "+" + digits
	if strings.HasPrefix(digits, "996") {
		if len(digits) != 12 {
			return "", bad
		}
		return n, nil
	}
	if !e164.MatchString(n) {
		return "", bad
	}
	return n, nil
}
