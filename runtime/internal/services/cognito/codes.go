package cognito

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

const codeTTL = 24 * time.Hour

type pendingCode struct {
	code    string
	expires time.Time
}

func (h *Handler) storeCode(poolID, username, purpose, code string) {
	if h.pendingCodes == nil {
		h.pendingCodes = &sync.Map{}
	}
	key := codeKey(poolID, username, purpose)
	h.pendingCodes.Store(key, pendingCode{code: code, expires: time.Now().UTC().Add(codeTTL)})
}

func (h *Handler) verifyCode(poolID, username, purpose, code string) bool {
	if h.pendingCodes == nil {
		return false
	}
	key := codeKey(poolID, username, purpose)
	v, ok := h.pendingCodes.Load(key)
	if !ok {
		return false
	}
	pending, ok := v.(pendingCode)
	if !ok || time.Now().UTC().After(pending.expires) {
		h.pendingCodes.Delete(key)
		return false
	}
	if pending.code != strings.TrimSpace(code) {
		return false
	}
	h.pendingCodes.Delete(key)
	return true
}

func (h *Handler) peekCode(poolID, username, purpose string) string {
	if h.pendingCodes == nil {
		return ""
	}
	v, ok := h.pendingCodes.Load(codeKey(poolID, username, purpose))
	if !ok {
		return ""
	}
	pending, ok := v.(pendingCode)
	if !ok || time.Now().UTC().After(pending.expires) {
		return ""
	}
	return pending.code
}

func codeKey(poolID, username, purpose string) string {
	return poolID + "|" + username + "|" + purpose
}

func randomNumericCode(digits int) (string, error) {
	if digits <= 0 {
		digits = 6
	}
	max := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n.Int64()), nil
}

func maskDestination(value, medium string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		if strings.EqualFold(medium, "SMS") {
			return "+*******1234"
		}
		return "a***@example.com"
	}
	if strings.EqualFold(medium, "SMS") || strings.HasPrefix(value, "+") {
		if len(value) <= 4 {
			return "+*******" + value
		}
		return "+*******" + value[len(value)-4:]
	}
	at := strings.LastIndex(value, "@")
	if at <= 1 {
		return value[:1] + "***"
	}
	return value[:1] + "***" + value[at:]
}

func deliveryMediumForAttrs(attrs []map[string]string) (medium, attrName, destination string) {
	email := attrValue(attrs, "email")
	phone := attrValue(attrs, "phone_number")
	if email != "" {
		return "EMAIL", "email", maskDestination(email, "EMAIL")
	}
	if phone != "" {
		return "SMS", "phone_number", maskDestination(phone, "SMS")
	}
	return "EMAIL", "email", maskDestination("", "EMAIL")
}

func poolAllowsSelfSignUp(configJSON string) bool {
	var cfg map[string]any
	if strings.TrimSpace(configJSON) == "" {
		return true
	}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return true
	}
	adminCfg, ok := cfg["AdminCreateUserConfig"].(map[string]any)
	if !ok {
		return true
	}
	only, ok := adminCfg["AllowAdminCreateUserOnly"].(bool)
	return !ok || !only
}
