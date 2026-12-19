package validate

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

const PreviewTTL = time.Hour

func previewSig(secret, kind, slug string, exp int64) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(kind + ":" + slug + ":" + strconv.FormatInt(exp, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// PreviewToken returns "<exp>.<hmac>" valid for one hour.
func PreviewToken(secret, kind, slug string, now time.Time) string {
	exp := now.Add(PreviewTTL).Unix()
	return strconv.FormatInt(exp, 10) + "." + previewSig(secret, kind, slug, exp)
}

// CheckPreviewToken verifies signature and expiry in constant time.
func CheckPreviewToken(secret, kind, slug, token string, now time.Time) bool {
	if secret == "" || token == "" {
		return false
	}
	a, b, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(a, 10, 64)
	if err != nil || now.Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(b), []byte(previewSig(secret, kind, slug, exp)))
}
