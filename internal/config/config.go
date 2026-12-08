package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contains the runtime configuration for the application.
type Config struct {
	Environment      string
	Port             string
	SiteURL          string
	TemplatesDir     string
	StaticDir        string
	BookingsFile     string
	CSRFSecret       []byte
	CSRFSecretSource string
	SecureCookies    bool
	TrustProxy       bool

	BookingRateCount  int
	BookingRateWindow time.Duration

	PhoneDisplay     string
	PhoneE164        string
	WhatsAppNumber   string
	Email            string
	GoogleReviewsURL string

	BusinessLatitude  float64
	BusinessLongitude float64
	SocialProfiles    []string

	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTo       string
	SMTPEnabled  bool

	GeneratedCSRFSecret bool
}

// Load reads configuration from the environment, applying safe local defaults.
func Load() (Config, error) {
	cfg := Config{
		Environment:       environment(),
		Port:              env("PORT", "8080"),
		SiteURL:           strings.TrimRight(siteURL(), "/"),
		TemplatesDir:      env("TEMPLATES_DIR", "templates"),
		StaticDir:         env("STATIC_DIR", "static"),
		BookingsFile:      bookingsFilePath(),
		SecureCookies:     envBool("COOKIE_SECURE", environment() == "production"),
		TrustProxy:        envBool("TRUST_PROXY", os.Getenv("VERCEL") != ""),
		BookingRateCount:  envInt("BOOKING_RATE_COUNT", 10),
		BookingRateWindow: envDuration("BOOKING_RATE_WINDOW", 15*time.Minute),
		PhoneDisplay:      env("PHONE_DISPLAY", "+250 788 474 424"),
		PhoneE164:         env("PHONE_E164", "+250788474424"),
		WhatsAppNumber:    env("WHATSAPP_NUMBER", "250788474424"),
		Email:             env("CONTACT_EMAIL", "kigalisafari.taxi@gmail.com"),
		GoogleReviewsURL:  env("GOOGLE_REVIEWS_URL", ""),

		BusinessLatitude:  envFloat("BUSINESS_LATITUDE", -1.9441),
		BusinessLongitude: envFloat("BUSINESS_LONGITUDE", 30.0619),
		SocialProfiles:    envList("SOCIAL_PROFILES"),

		SMTPHost:     env("SMTP_HOST", ""),
		SMTPPort:     env("SMTP_PORT", "587"),
		SMTPUsername: env("SMTP_USERNAME", ""),
		SMTPPassword: env("SMTP_PASSWORD", ""),
		SMTPFrom:     env("SMTP_FROM", ""),
		SMTPTo:       env("SMTP_TO", ""),
	}

	if cfg.Port == "" {
		return Config{}, errors.New("PORT must not be empty")
	}
	if !strings.HasPrefix(cfg.SiteURL, "http://") && !strings.HasPrefix(cfg.SiteURL, "https://") {
		return Config{}, fmt.Errorf("SITE_URL must include an http or https scheme")
	}
	if cfg.Environment == "production" && strings.HasPrefix(cfg.SiteURL, "http://") && strings.TrimSpace(os.Getenv("SITE_URL")) != "" {
		// Only reject an explicitly configured insecure URL. When no site URL
		// was provided, the platform vars may be absent and the localhost
		// fallback is kept so the site still boots; it only affects SEO tags.
		return Config{}, errors.New("SITE_URL must use https in production")
	}
	if cfg.BookingRateCount < 1 {
		return Config{}, errors.New("BOOKING_RATE_COUNT must be at least 1")
	}
	if cfg.BookingRateWindow < time.Minute {
		return Config{}, errors.New("BOOKING_RATE_WINDOW must be at least one minute")
	}

	secret := os.Getenv("CSRF_SECRET")
	if secret == "" {
		if cfg.IsProduction() {
			// Hosting platforms expose a stable, non-public project ID at
			// runtime. Deriving the CSRF key from it keeps forms working
			// across serverless instances even when the operator has not set
			// CSRF_SECRET yet; setting the variable is still recommended.
			if derived := platformCSRFSecret(); derived != "" {
				cfg.CSRFSecret = []byte(derived)
				cfg.CSRFSecretSource = "platform"
				cfg.GeneratedCSRFSecret = true
			} else {
				return Config{}, errors.New("CSRF_SECRET must be set in production")
			}
		} else {
			raw := make([]byte, 32)
			if _, err := rand.Read(raw); err != nil {
				return Config{}, fmt.Errorf("generate CSRF secret: %w", err)
			}
			cfg.CSRFSecret = []byte(base64.RawURLEncoding.EncodeToString(raw))
			cfg.CSRFSecretSource = "generated"
			cfg.GeneratedCSRFSecret = true
		}
	} else {
		if len(secret) < 32 {
			return Config{}, errors.New("CSRF_SECRET must be at least 32 characters")
		}
		cfg.CSRFSecret = []byte(secret)
		cfg.CSRFSecretSource = "environment"
	}

	// SMTP is enabled only when all required fields are present; otherwise the
	// booking flow still works and just skips the email notification.
	cfg.SMTPEnabled = cfg.SMTPHost != "" && cfg.SMTPUsername != "" &&
		cfg.SMTPPassword != "" && cfg.SMTPTo != ""
	if cfg.SMTPFrom == "" {
		cfg.SMTPFrom = cfg.SMTPUsername
	}

	return cfg, nil
}

func (c Config) IsProduction() bool {
	return c.Environment == "production"
}

// environment decides the runtime environment. Serverless platforms count as
// production unless APP_ENV explicitly says otherwise.
func environment() string {
	if value := strings.TrimSpace(os.Getenv("APP_ENV")); value != "" {
		return value
	}
	if os.Getenv("VERCEL") != "" || os.Getenv("RENDER") != "" ||
		os.Getenv("RAILWAY_ENVIRONMENT") != "" || os.Getenv("KOYEB") != "" {
		return "production"
	}
	return "development"
}

// siteURL resolves the public origin. Hosting platforms inject a public
// hostname at runtime; use it so deploys work without setting SITE_URL.
func siteURL() string {
	if value := strings.TrimSpace(os.Getenv("SITE_URL")); value != "" {
		return value
	}
	for _, key := range []string{
		"RENDER_EXTERNAL_URL",
		"RAILWAY_PUBLIC_DOMAIN",
		"KOYEB_PUBLIC_DOMAIN",
		"VERCEL_PROJECT_PRODUCTION_URL",
		"VERCEL_URL",
		"FLY_APP_NAME",
	} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
			return value
		}
		if key == "FLY_APP_NAME" {
			return "https://" + value + ".fly.dev"
		}
		return "https://" + value
	}
	return "http://localhost:8080"
}

// bookingsFilePath keeps the append-only booking log writable on serverless
// platforms, where only /tmp accepts writes.
func bookingsFilePath() string {
	if value := strings.TrimSpace(os.Getenv("BOOKINGS_FILE")); value != "" {
		return value
	}
	if os.Getenv("VERCEL") != "" {
		return "/tmp/bookings.jsonl"
	}
	return "data/bookings.jsonl"
}

// platformCSRFSecret derives a stable, non-public CSRF key from the hosting
// platform's own project identifier. The identifier is not exposed on the
// public site, so the derived key stays secret while surviving restarts and
// spanning serverless instances.
func platformCSRFSecret() string {
	for _, key := range []string{
		"VERCEL_PROJECT_ID",
		"RENDER_SERVICE_ID",
		"RAILWAY_PROJECT_ID",
		"KOYEB_APP_ID",
	} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			sum := sha256.Sum256([]byte("kigali-safari-taxi-csrf-v1:" + value))
			return base64.RawURLEncoding.EncodeToString(sum[:])
		}
	}
	return ""
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func envFloat(key string, fallback float64) float64 {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return fallback
	}
	return parsed
}

// envList reads a comma-separated value into a trimmed, non-empty slice.
func envList(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			items = append(items, trimmed)
		}
	}
	if len(items) == 0 {
		return nil
	}
	return items
}
