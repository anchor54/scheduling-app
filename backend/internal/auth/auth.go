// Package auth hashes passwords and issues signed bearer tokens using only the
// standard library (PBKDF2-SHA256 and HMAC-SHA256).
package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Hasher hashes passwords. Iterations default to 210,000 (OWASP 2023 guidance for PBKDF2-SHA256).
type Hasher struct{ Iterations int }

func (h Hasher) iter() int {
	if h.Iterations <= 0 {
		return 210_000
	}
	return h.Iterations
}

func (h Hasher) Hash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, h.iter(), 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", h.iter(), b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

func (Hasher) Verify(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	salt, err1 := b64.DecodeString(parts[2])
	want, err2 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

type Claims struct {
	UserID int64  `json:"sub"`
	Role   string `json:"role"`
	Exp    int64  `json:"exp"`
}

var ErrBadToken = errors.New("invalid or expired token")

// Tokens signs claims as "<payload>.<signature>", both base64url.
type Tokens struct {
	Secret []byte
	TTL    time.Duration
	Now    func() time.Time
}

func (t Tokens) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

func (t Tokens) Issue(userID int64, role string) (string, error) {
	ttl := t.TTL
	if ttl == 0 {
		ttl = 30 * 24 * time.Hour
	}
	payload, err := json.Marshal(Claims{UserID: userID, Role: role, Exp: t.now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	p := b64.EncodeToString(payload)
	return p + "." + b64.EncodeToString(t.sign(p)), nil
}

func (t Tokens) Parse(token string) (Claims, error) {
	p, sig, ok := strings.Cut(token, ".")
	if !ok {
		return Claims{}, ErrBadToken
	}
	gotSig, err := b64.DecodeString(sig)
	if err != nil || !hmac.Equal(gotSig, t.sign(p)) {
		return Claims{}, ErrBadToken
	}
	raw, err := b64.DecodeString(p)
	if err != nil {
		return Claims{}, ErrBadToken
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Exp < t.now().Unix() {
		return Claims{}, ErrBadToken
	}
	return c, nil
}

func (t Tokens) sign(payload string) []byte {
	m := hmac.New(sha256.New, t.Secret)
	m.Write([]byte(payload))
	return m.Sum(nil)
}
