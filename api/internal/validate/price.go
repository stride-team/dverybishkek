package validate

import (
	"errors"
	"strconv"
	"strings"
)

const maxPriceSom = 100_000_000

// ParsePrice reads a price typed in the admin. Empty = nil ("по запросу"). 0 and negatives are rejected.
func ParsePrice(s string) (*int64, error) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(strings.TrimSpace(s))
	if s == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, errors.New("Цена — целое число сомов")
	}
	if err := CheckPrice(&n); err != nil {
		return nil, err
	}
	return &n, nil
}

// CheckPrice validates a decoded price. nil is allowed.
func CheckPrice(p *int64) error {
	if p == nil {
		return nil
	}
	if *p <= 0 {
		return errors.New("Цена должна быть больше нуля или пустой («по запросу»)")
	}
	if *p > maxPriceSom {
		return errors.New("Цена слишком большая")
	}
	return nil
}

func CheckPriceKind(k string) bool { return k == "from" || k == "exact" }
