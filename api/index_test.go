package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestHandlerServesHome exercises the same code path Vercel uses: config
// loading, template parsing, router construction and a full homepage render.
func TestHandlerServesHome(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("TEMPLATES_DIR", filepath.Join("..", "templates"))
	t.Setenv("STATIC_DIR", filepath.Join("..", "static"))
	t.Setenv("BOOKINGS_FILE", filepath.Join(t.TempDir(), "bookings.jsonl"))

	recorder := httptest.NewRecorder()
	Handler(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "Discover Rwanda") {
		t.Fatal("expected the homepage hero content in the response")
	}
	if cookie := recorder.Result().Cookies(); len(cookie) == 0 {
		t.Fatal("expected the CSRF cookie to be set")
	}
}
