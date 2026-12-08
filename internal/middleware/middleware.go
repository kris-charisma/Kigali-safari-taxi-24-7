package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

type contextKey string

const (
	requestIDKey contextKey = "request_id"
	nonceKey     contextKey = "csp_nonce"
	clientIPKey  contextKey = "client_ip"
)

// RequestID attaches an unpredictable request identifier to the context and
// response. Client-supplied identifiers are not trusted.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := randomHex(12)
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestLogger emits one structured line per request without logging form PII.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			logger.Info("http request",
				"request_id", RequestIDFromContext(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", recorder.status,
				"bytes", recorder.bytes,
				"duration_ms", time.Since(started).Milliseconds(),
				"remote_ip", ClientIPFromContext(r.Context()),
			)
		})
	}
}

// Recoverer turns a panic into a logged 500 rather than crashing the process.
func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic recovered",
						"request_id", RequestIDFromContext(r.Context()),
						"error", fmt.Sprint(recovered),
						"stack", string(debug.Stack()),
					)
					http.Error(w, "Something went wrong. Please try again.", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders applies a strict baseline policy. The per-request nonce is
// available to templates for JSON-LD structured data.
func SecurityHeaders(secure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nonce := randomHex(18)
			if nonce == "" {
				http.Error(w, "Unable to establish a secure response.", http.StatusInternalServerError)
				return
			}

			h := w.Header()
			h.Set("Content-Security-Policy",
				"default-src 'self'; base-uri 'self'; object-src 'none'; "+
					"frame-ancestors 'none'; form-action 'self'; img-src 'self' data:; "+
					"font-src 'self'; style-src 'self' 'unsafe-inline'; "+
					"script-src 'self' 'nonce-"+nonce+"'; connect-src 'self'; "+
					"manifest-src 'self'; worker-src 'self'")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			h.Set("X-XSS-Protection", "0")
			if secure {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
			}

			ctx := context.WithValue(r.Context(), nonceKey, nonce)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ClientIP resolves a validated IP, honouring forwarding headers only when the
// deployment explicitly declares a trusted reverse proxy.
func ClientIP(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := remoteIP(r.RemoteAddr)
			if trustProxy {
				if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
					parts := strings.Split(forwarded, ",")
					if parsed := net.ParseIP(strings.TrimSpace(parts[0])); parsed != nil {
						ip = parsed.String()
					}
				} else if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
					if parsed := net.ParseIP(realIP); parsed != nil {
						ip = parsed.String()
					}
				}
			}
			ctx := context.WithValue(r.Context(), clientIPKey, ip)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func NonceFromContext(ctx context.Context) string {
	value, _ := ctx.Value(nonceKey).(string)
	return value
}

func ClientIPFromContext(ctx context.Context) string {
	value, _ := ctx.Value(clientIPKey).(string)
	return value
}

func remoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		if parsed := net.ParseIP(host); parsed != nil {
			return parsed.String()
		}
	}
	if parsed := net.ParseIP(remoteAddr); parsed != nil {
		return parsed.String()
	}
	return "unknown"
}

func randomHex(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// IsHTMX reports whether the request originated from htmx.
func IsHTMX(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

// RetryAfterHeader sets a standards-compliant integer retry hint.
func RetryAfterHeader(w http.ResponseWriter, duration time.Duration) {
	seconds := int(duration.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
}
