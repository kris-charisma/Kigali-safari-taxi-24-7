package services

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrCSRFMissing   = errors.New("security token is missing")
	ErrCSRFInvalid   = errors.New("security token is invalid")
	ErrCSRFDuplicate = errors.New("this request has already been submitted")
)

// CSRFManager provides a signed, single-submit token tied to an HttpOnly
// same-site cookie. Tokens are only consumed after a successful submission.
type CSRFManager struct {
	secret    []byte
	secure    bool
	ttl       time.Duration
	cookie    string
	mu        sync.Mutex
	used      map[string]time.Time
	lastSweep time.Time
}

func NewCSRFManager(secret []byte, secure bool) *CSRFManager {
	return &CSRFManager{
		secret:    secret,
		secure:    secure,
		ttl:       8 * time.Hour,
		cookie:    "kst_csrf",
		used:      make(map[string]time.Time),
		lastSweep: time.Now(),
	}
}

// Token returns a form token, creating the browser-bound cookie when needed.
func (m *CSRFManager) Token(w http.ResponseWriter, r *http.Request) (string, error) {
	cookieValue := ""
	if cookie, err := r.Cookie(m.cookie); err == nil && len(cookie.Value) >= 20 && len(cookie.Value) <= 128 {
		cookieValue = cookie.Value
	}

	if cookieValue == "" {
		random := make([]byte, 32)
		if _, err := rand.Read(random); err != nil {
			return "", fmt.Errorf("generate CSRF cookie: %w", err)
		}
		cookieValue = base64.RawURLEncoding.EncodeToString(random)
		http.SetCookie(w, &http.Cookie{
			Name:     m.cookie,
			Value:    cookieValue,
			Path:     "/",
			MaxAge:   int(m.ttl.Seconds()),
			HttpOnly: true,
			Secure:   m.secure,
			SameSite: http.SameSiteLaxMode,
		})
	}

	nonce := make([]byte, 24)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate CSRF nonce: %w", err)
	}
	payload := strconv.FormatInt(time.Now().Unix(), 10) + "." + base64.RawURLEncoding.EncodeToString(nonce)
	signature := m.sign(cookieValue, payload)
	return payload + "." + signature, nil
}

// Verify checks the signature, age and cookie binding without consuming it.
func (m *CSRFManager) Verify(r *http.Request, token string) error {
	if token == "" {
		return ErrCSRFMissing
	}
	cookie, err := r.Cookie(m.cookie)
	if err != nil || cookie.Value == "" {
		return ErrCSRFMissing
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrCSRFInvalid
	}
	timestamp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return ErrCSRFInvalid
	}
	issued := time.Unix(timestamp, 0)
	age := time.Since(issued)
	if age < -5*time.Second || age > m.ttl {
		return ErrCSRFInvalid
	}

	payload := parts[0] + "." + parts[1]
	expected := m.sign(cookie.Value, payload)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return ErrCSRFInvalid
	}
	return nil
}

// Consume atomically marks a valid token as used. It returns false if the token
// has already been consumed.
func (m *CSRFManager) Consume(token string) bool {
	expiry := time.Now().Add(m.ttl)
	hash := sha256.Sum256([]byte(token))
	key := base64.RawURLEncoding.EncodeToString(hash[:])

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sweepLocked(time.Now())
	if _, exists := m.used[key]; exists {
		return false
	}
	m.used[key] = expiry
	return true
}

// Release reverses a reservation if persistence fails, allowing a genuine retry.
func (m *CSRFManager) Release(token string) {
	hash := sha256.Sum256([]byte(token))
	key := base64.RawURLEncoding.EncodeToString(hash[:])
	m.mu.Lock()
	delete(m.used, key)
	m.mu.Unlock()
}

func (m *CSRFManager) sign(cookieValue, payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(cookieValue))
	mac.Write([]byte("\n"))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *CSRFManager) sweepLocked(now time.Time) {
	if now.Sub(m.lastSweep) < 10*time.Minute {
		return
	}
	for key, expiry := range m.used {
		if now.After(expiry) {
			delete(m.used, key)
		}
	}
	m.lastSweep = now
}

// CSRFErrorIsDuplicate lets handlers distinguish a friendly replay response.
func CSRFErrorIsDuplicate(err error) bool {
	return errors.Is(err, ErrCSRFDuplicate)
}
