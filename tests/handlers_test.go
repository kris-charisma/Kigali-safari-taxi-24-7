package tests

import (
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"kigalisafaritaxi/internal/config"
	"kigalisafaritaxi/internal/handlers"
	"kigalisafaritaxi/internal/services"
	"kigalisafaritaxi/internal/web"
)

var (
	csrfInputPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)
	referencePattern = regexp.MustCompile(`KST-\d{8}-[A-Z0-9]{5}`)
)

type testApp struct {
	server       *httptest.Server
	client       *http.Client
	bookingsPath string
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not resolve test file path")
	}
	return filepath.Dir(filepath.Dir(file))
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	return newTestAppWithLimit(t, 50)
}

func newTestAppWithLimit(t *testing.T, requests int) *testApp {
	t.Helper()

	root := repoRoot(t)
	bookingsPath := filepath.Join(t.TempDir(), "bookings.jsonl")

	cfg := config.Config{
		Environment:       "development",
		Port:              "8080",
		SiteURL:           "http://example.test",
		TemplatesDir:      filepath.Join(root, "templates"),
		StaticDir:         filepath.Join(root, "static"),
		BookingsFile:      bookingsPath,
		CSRFSecret:        []byte("test-secret-used-only-by-integration-tests"),
		BookingRateCount:  requests,
		BookingRateWindow: time.Minute,
		PhoneDisplay:      "+250 788 474 424",
		PhoneE164:         "+250788474424",
		WhatsAppNumber:    "250788474424",
		Email:             "kigalisafari.taxi@gmail.com",
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	renderer, err := web.NewRenderer(cfg.TemplatesDir, false)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	store := services.NewBookingStore(bookingsPath)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close booking store: %v", err)
		}
	})

	app, err := handlers.New(
		cfg,
		renderer,
		store,
		services.NewCSRFManager(cfg.CSRFSecret, false),
		services.NewRateLimiter(cfg.BookingRateCount, cfg.BookingRateWindow),
		nil, // mailer: booking emails are not exercised in this test
		logger,
	)
	if err != nil {
		t.Fatalf("handlers.New: %v", err)
	}

	server := httptest.NewServer(app.Routes())
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}

	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &testApp{server: server, client: client, bookingsPath: bookingsPath}
}

func (a *testApp) get(t *testing.T, path string) (*http.Response, string) {
	t.Helper()
	resp, err := a.client.Get(a.server.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read GET %s body: %v", path, err)
	}
	return resp, string(body)
}

func (a *testApp) token(t *testing.T) string {
	t.Helper()
	resp, body := a.get(t, "/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / returned %d", resp.StatusCode)
	}
	match := csrfInputPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("could not find a CSRF token in the rendered booking form")
	}
	return match[1]
}

func validBookingForm() url.Values {
	return url.Values{
		"pickup":       {"Kigali International Airport"},
		"destination":  {"Volcanoes National Park"},
		"pickup_date":  {time.Now().In(kigaliLocation()).AddDate(0, 0, 2).Format("2006-01-02")},
		"pickup_time":  {"09:30"},
		"passengers":   {"2"},
		"service_type": {"Airport Transfer"},
		"full_name":    {"Aline Uwase"},
		"phone":        {"+250 788 474 424"},
		"email":        {"aline@example.com"},
		"details":      {"Flight WB 123, two suitcases."},
		"consent":      {"on"},
	}
}

func (a *testApp) postBooking(t *testing.T, form url.Values, htmx bool) (*http.Response, string) {
	t.Helper()

	request, err := http.NewRequest(http.MethodPost, a.server.URL+"/booking", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("build booking request: %v", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", a.server.URL)
	if htmx {
		request.Header.Set("HX-Request", "true")
	}

	resp, err := a.client.Do(request)
	if err != nil {
		t.Fatalf("POST /booking: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read POST /booking body: %v", err)
	}
	return resp, string(body)
}

func kigaliLocation() *time.Location {
	location, err := time.LoadLocation("Africa/Kigali")
	if err != nil {
		return time.FixedZone("CAT", 2*60*60)
	}
	return location
}

func TestPublicPagesAndSEOEndpoints(t *testing.T) {
	app := newTestApp(t)

	t.Run("homepage", func(t *testing.T) {
		resp, body := app.get(t, "/")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Fatalf("unexpected content type %q", got)
		}
		csp := resp.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("unexpected CSP: %q", csp)
		}
		if resp.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatal("missing X-Frame-Options: DENY")
		}
		if resp.Header.Get("X-Request-ID") == "" {
			t.Fatal("missing X-Request-ID header")
		}
		for _, expected := range []string{
			"<!doctype html>",
			"Kigali Safari Taxi 24/7",
			`id="booking"`,
			`name="viewport"`,
			`application/ld+json`,
			"Available 24/7",
			"Request a Booking",
			"not a confirmed booking",
			"+250 788 474 424",
			"kigalisafari.taxi@gmail.com",
		} {
			if !strings.Contains(body, expected) {
				t.Errorf("homepage is missing %q", expected)
			}
		}
		if strings.Contains(body, "5.0 out of 5") || strings.Contains(body, "reviews verified") {
			t.Error("homepage appears to contain fabricated social proof")
		}

		// Structured data must be a JSON object, never a quoted JSON string.
		ldBlock := regexp.MustCompile(`(?s)<script type="application/ld\+json"[^>]*>(.*?)</script>`).FindStringSubmatch(body)
		if ldBlock == nil {
			t.Fatal("homepage is missing the JSON-LD script block")
		}
		var ld map[string]any
		if err := json.Unmarshal([]byte(ldBlock[1]), &ld); err != nil {
			t.Fatalf("JSON-LD is not a valid top-level JSON object: %v", err)
		}
		if ld["@context"] != "https://schema.org" {
			t.Errorf("unexpected JSON-LD @context: %v", ld["@context"])
		}
		if _, ok := ld["@graph"].([]any); !ok {
			t.Errorf("JSON-LD @graph is missing or not an array")
		}

		for _, landingPath := range []string{
			"/airport-transfers-kigali",
			"/private-taxi-kigali",
			"/safari-transfers-rwanda",
			"/kigali-city-tours",
		} {
			if !strings.Contains(body, `href="`+landingPath+`"`) {
				t.Errorf("homepage is missing an internal link to %s", landingPath)
			}
		}
	})

	t.Run("sitemap", func(t *testing.T) {
		resp, body := app.get(t, "/sitemap.xml")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Type"); !strings.Contains(got, "xml") {
			t.Fatalf("unexpected content type %q", got)
		}
		for _, expected := range []string{
			"<urlset",
			"http://example.test/",
			"http://example.test/airport-transfers-kigali",
			"http://example.test/private-taxi-kigali",
			"http://example.test/safari-transfers-rwanda",
			"http://example.test/kigali-city-tours",
		} {
			if !strings.Contains(body, expected) {
				t.Errorf("sitemap is missing %q", expected)
			}
		}
	})

	t.Run("robots", func(t *testing.T) {
		resp, body := app.get(t, "/robots.txt")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if !strings.Contains(body, "Sitemap: http://example.test/sitemap.xml") {
			t.Fatalf("robots.txt is missing the sitemap reference: %q", body)
		}
	})

	t.Run("health", func(t *testing.T) {
		resp, body := app.get(t, "/healthz")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			t.Fatalf("health response is not JSON: %v", err)
		}
		if payload["status"] != "ok" {
			t.Fatalf("unexpected health payload: %v", payload)
		}
	})

	t.Run("static assets", func(t *testing.T) {
		for path, contentType := range map[string]string{
			"/static/css/app.css":               "text/css",
			"/static/js/site.js":                "javascript",
			"/static/img/hero-1280.avif":        "image/avif",
			"/static/img/hero-1280.webp":        "image/webp",
			"/static/fonts/manrope-latin.woff2": "font/woff2",
			"/static/img/topography.svg":        "image/svg+xml",
		} {
			resp, _ := app.get(t, path)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s returned %d", path, resp.StatusCode)
				continue
			}
			if got := resp.Header.Get("Content-Type"); !strings.Contains(got, contentType) {
				t.Errorf("GET %s content type = %q, want %q", path, got, contentType)
			}
		}
	})

	t.Run("favicons", func(t *testing.T) {
		for path, contentType := range map[string]string{
			"/favicon.ico":          "image/x-icon",
			"/favicon.svg":          "image/svg+xml",
			"/apple-touch-icon.png": "image/png",
		} {
			resp, _ := app.get(t, path)
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s returned %d", path, resp.StatusCode)
				continue
			}
			if got := resp.Header.Get("Content-Type"); !strings.Contains(got, contentType) {
				t.Errorf("GET %s content type = %q, want %q", path, got, contentType)
			}
		}
	})

	t.Run("not found", func(t *testing.T) {
		resp, body := app.get(t, "/this-road-does-not-exist")
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", resp.StatusCode)
		}
		if !strings.Contains(body, "That road leads nowhere.") {
			t.Error("404 page is missing its headline")
		}
		if !strings.Contains(body, "noindex, nofollow") {
			t.Error("404 page should not be indexable")
		}
	})
}

func TestServiceLandingPages(t *testing.T) {
	app := newTestApp(t)

	pages := []struct {
		path        string
		wantTitle   string
		wantH1      string
		serviceType string
		related     []string
	}{
		{
			path:        "/airport-transfers-kigali",
			wantTitle:   "Airport Transfers Kigali 24/7 | Kigali Safari Taxi",
			wantH1:      "Airport Transfers in Kigali.",
			serviceType: "Airport Transfer",
			related:     []string{"/private-taxi-kigali", "/safari-transfers-rwanda", "/kigali-city-tours"},
		},
		{
			path:        "/private-taxi-kigali",
			wantTitle:   "Private Taxi Kigali & Private Driver | Kigali Safari Taxi",
			wantH1:      "Private Taxi in Kigali.",
			serviceType: "Private Taxi",
			related:     []string{"/airport-transfers-kigali", "/safari-transfers-rwanda", "/kigali-city-tours"},
		},
		{
			path:        "/safari-transfers-rwanda",
			wantTitle:   "Safari Transfers Rwanda | Kigali Safari Taxi 24/7",
			wantH1:      "Safari Transfers in Rwanda.",
			serviceType: "Safari Transfer",
			related:     []string{"/airport-transfers-kigali", "/private-taxi-kigali", "/kigali-city-tours"},
		},
		{
			path:        "/kigali-city-tours",
			wantTitle:   "Kigali City Tours & Private Driver | Kigali Safari Taxi",
			wantH1:      "Kigali City Tours.",
			serviceType: "City Tour",
			related:     []string{"/airport-transfers-kigali", "/private-taxi-kigali", "/safari-transfers-rwanda"},
		},
	}

	titlePattern := regexp.MustCompile(`<title>([^<]+)</title>`)
	descPattern := regexp.MustCompile(`<meta name="description" content="([^"]+)">`)
	ldPattern := regexp.MustCompile(`(?s)<script type="application/ld\+json"[^>]*>(.*?)</script>`)

	seenTitles := make(map[string]string)
	seenDescriptions := make(map[string]string)

	for _, tc := range pages {
		tc := tc
		t.Run(strings.TrimPrefix(tc.path, "/"), func(t *testing.T) {
			resp, body := app.get(t, tc.path)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected 200, got %d", resp.StatusCode)
			}
			if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Fatalf("unexpected content type %q", got)
			}
			if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Errorf("missing CSP on landing page")
			}

			titleMatch := titlePattern.FindStringSubmatch(body)
			if len(titleMatch) != 2 {
				t.Fatal("landing page has no <title>")
			}
			title := html.UnescapeString(titleMatch[1])
			if title != tc.wantTitle {
				t.Errorf("title = %q, want %q", title, tc.wantTitle)
			}
			if other, dup := seenTitles[title]; dup {
				t.Errorf("title %q is shared with %s", title, other)
			}
			seenTitles[title] = tc.path

			descMatch := descPattern.FindStringSubmatch(body)
			if len(descMatch) != 2 {
				t.Fatal("landing page has no meta description")
			}
			description := html.UnescapeString(descMatch[1])
			if len(description) < 80 || len(description) > 170 {
				t.Errorf("meta description length %d is outside the expected range: %q", len(description), description)
			}
			if other, dup := seenDescriptions[description]; dup {
				t.Errorf("meta description for %s duplicates %s", tc.path, other)
			}
			seenDescriptions[description] = tc.path

			if got := strings.Count(body, "<h1"); got != 1 {
				t.Errorf("expected exactly one <h1>, found %d", got)
			}
			if !strings.Contains(body, tc.wantH1) {
				t.Errorf("landing page is missing its headline %q", tc.wantH1)
			}
			if !strings.Contains(body, `<link rel="canonical" href="http://example.test`+tc.path+`">`) {
				t.Errorf("landing page canonical does not point to %s", tc.path)
			}
			if !strings.Contains(body, `name="robots" content="index, follow`) {
				t.Error("landing page should be indexable")
			}
			if strings.Contains(body, "noindex") {
				t.Error("landing page must not contain noindex")
			}
			if !strings.Contains(body, `href="/#booking"`) {
				t.Error("landing page is missing its booking call to action")
			}
			for _, related := range tc.related {
				if !strings.Contains(body, `href="`+related+`"`) {
					t.Errorf("landing page is missing internal link to %s", related)
				}
			}

			ldBlock := ldPattern.FindStringSubmatch(body)
			if ldBlock == nil {
				t.Fatal("landing page is missing the JSON-LD script block")
			}
			var ld map[string]any
			if err := json.Unmarshal([]byte(ldBlock[1]), &ld); err != nil {
				t.Fatalf("JSON-LD is not a valid top-level JSON object: %v", err)
			}
			if ld["@context"] != "https://schema.org" {
				t.Errorf("unexpected JSON-LD @context: %v", ld["@context"])
			}
			graph, ok := ld["@graph"].([]any)
			if !ok {
				t.Fatal("JSON-LD @graph is missing or not an array")
			}
			nodes := make(map[string]map[string]any)
			for _, raw := range graph {
				node, ok := raw.(map[string]any)
				if !ok {
					t.Fatalf("JSON-LD graph entry is not an object: %T", raw)
				}
				if nodeType, ok := node["@type"].(string); ok {
					nodes[nodeType] = node
				}
			}
			for _, required := range []string{"LocalBusiness", "Service", "BreadcrumbList", "FAQPage"} {
				if _, ok := nodes[required]; !ok {
					t.Errorf("JSON-LD graph is missing %s", required)
				}
			}

			service := nodes["Service"]
			wantURL := "http://example.test" + tc.path
			if service["url"] != wantURL {
				t.Errorf("Service url = %v, want %s", service["url"], wantURL)
			}
			if service["serviceType"] != tc.serviceType {
				t.Errorf("Service serviceType = %v, want %s", service["serviceType"], tc.serviceType)
			}
			provider, _ := service["provider"].(map[string]any)
			if provider == nil || provider["@id"] != "http://example.test/#business" {
				t.Errorf("Service provider is not linked to the business node: %v", service["provider"])
			}

			faq := nodes["FAQPage"]
			questions, _ := faq["mainEntity"].([]any)
			if len(questions) < 5 {
				t.Errorf("FAQPage should carry at least 5 questions, got %d", len(questions))
			}
			if got := strings.Count(body, `class="faq-item"`); got != len(questions) {
				t.Errorf("visible FAQ count %d does not match FAQPage schema count %d", got, len(questions))
			}
			for _, raw := range questions {
				question, ok := raw.(map[string]any)
				if !ok {
					t.Fatalf("FAQ entry is not an object: %T", raw)
				}
				name, _ := question["name"].(string)
				answer, _ := question["acceptedAnswer"].(map[string]any)
				text, _ := answer["text"].(string)
				if name == "" || text == "" {
					t.Errorf("FAQ entry is missing a question or answer: %v", question)
				}
			}

			breadcrumb := nodes["BreadcrumbList"]
			items, _ := breadcrumb["itemListElement"].([]any)
			if len(items) != 2 {
				t.Errorf("BreadcrumbList should have 2 items, got %d", len(items))
			}
			if !strings.Contains(body, `class="faq-item"`) {
				t.Error("landing page does not render its FAQ section")
			}
		})
	}
}

func TestBookingSuccessHTMXAndReplayProtection(t *testing.T) {
	app := newTestApp(t)
	token := app.token(t)

	form := validBookingForm()
	form.Set("_csrf", token)

	resp, body := app.postBooking(t, form, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	for _, expected := range []string{"Request received", "not a confirmed booking yet", "Your reference", "Thank you, Aline Uwase"} {
		if !strings.Contains(body, expected) {
			t.Errorf("success partial is missing %q", expected)
		}
	}
	if strings.Contains(body, "Your booking is confirmed") || strings.Contains(body, "confirmed booking.") {
		t.Error("success partial must not claim the request is confirmed")
	}
	reference := referencePattern.FindString(body)
	if reference == "" {
		t.Fatal("success partial has no booking reference")
	}

	data, err := os.ReadFile(app.bookingsPath)
	if err != nil {
		t.Fatalf("read bookings file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 stored booking, got %d", len(lines))
	}
	var saved struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		Pickup        string `json:"pickup"`
		Destination   string `json:"destination"`
		FullName      string `json:"full_name"`
		Source        string `json:"source"`
		SchemaVersion int    `json:"schema_version"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &saved); err != nil {
		t.Fatalf("stored booking is not valid JSON: %v", err)
	}
	if saved.ID != reference {
		t.Errorf("stored reference %q does not match response %q", saved.ID, reference)
	}
	if saved.Status != "pending_confirmation" {
		t.Errorf("unexpected initial status %q", saved.Status)
	}
	if saved.Source != "website" || saved.SchemaVersion != 1 {
		t.Errorf("unexpected metadata: %+v", saved)
	}

	// Replaying the same token must not create a second request.
	replay, replayBody := app.postBooking(t, form, true)
	if replay.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on replay, got %d: %s", replay.StatusCode, replayBody)
	}
	if !strings.Contains(replayBody, "already been received") {
		t.Errorf("replay response should explain the duplicate: %s", replayBody)
	}
	data, err = os.ReadFile(app.bookingsPath)
	if err != nil {
		t.Fatalf("read bookings after replay: %v", err)
	}
	if got := len(strings.Split(strings.TrimSpace(string(data)), "\n")); got != 1 {
		t.Fatalf("replay stored another booking; file now has %d lines", got)
	}
}

func TestBookingValidationPreservesValues(t *testing.T) {
	app := newTestApp(t)
	token := app.token(t)

	form := validBookingForm()
	form.Set("_csrf", token)
	form.Set("full_name", "")
	form.Set("pickup_date", time.Now().In(kigaliLocation()).AddDate(0, 0, -3).Format("2006-01-02"))
	form.Set("email", "not-an-email")

	resp, body := app.postBooking(t, form, true)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", resp.StatusCode, body)
	}
	for _, expected := range []string{
		"Enter your full name.",
		"Pickup date cannot be in the past.",
		"Enter a valid email address.",
		`value="Kigali International Airport"`,
		`value="Volcanoes National Park"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("validation response is missing %q", expected)
		}
	}
	if _, err := os.Stat(app.bookingsPath); err == nil {
		t.Fatal("an invalid request must not create a bookings file")
	}
}

func TestBookingNonHTMXRedirect(t *testing.T) {
	app := newTestApp(t)
	token := app.token(t)

	form := validBookingForm()
	form.Set("_csrf", token)

	resp, body := app.postBooking(t, form, false)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", resp.StatusCode, body)
	}
	location := resp.Header.Get("Location")
	if !regexp.MustCompile(`^/\?booking=received&ref=KST-\d{8}-[A-Z0-9]{5}#booking$`).MatchString(location) {
		t.Fatalf("unexpected redirect location %q", location)
	}

	resp, page := app.get(t, location)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("receipt page returned %d", resp.StatusCode)
	}
	for _, expected := range []string{"Request received", "not a confirmed booking yet", referencePattern.FindString(location)} {
		if !strings.Contains(page, expected) {
			t.Errorf("receipt page is missing %q", expected)
		}
	}
}

func TestBookingRejectsCrossOriginAndHoneypot(t *testing.T) {
	app := newTestApp(t)

	t.Run("cross origin", func(t *testing.T) {
		token := app.token(t)
		form := validBookingForm()
		form.Set("_csrf", token)

		request, err := http.NewRequest(http.MethodPost, app.server.URL+"/booking", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", "https://malicious.example")

		resp, err := app.client.Do(request)
		if err != nil {
			t.Fatalf("POST: %v", err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", resp.StatusCode, body)
		}
	})

	t.Run("honeypot", func(t *testing.T) {
		token := app.token(t)
		form := validBookingForm()
		form.Set("_csrf", token)
		form.Set("company_website", "https://spam.example")

		resp, body := app.postBooking(t, form, true)
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d: %s", resp.StatusCode, body)
		}
		if !strings.Contains(body, "could not verify this submission") {
			t.Errorf("honeypot response is missing its explanation: %s", body)
		}
	})
}

func TestBookingRateLimit(t *testing.T) {
	app := newTestAppWithLimit(t, 1)

	token := app.token(t)
	form := validBookingForm()
	form.Set("_csrf", token)

	resp, body := app.postBooking(t, form, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first request expected 200, got %d: %s", resp.StatusCode, body)
	}

	token = app.token(t)
	form = validBookingForm()
	form.Set("_csrf", token)

	resp, body = app.postBooking(t, form, true)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second request expected 429, got %d: %s", resp.StatusCode, body)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("429 response should include a Retry-After header")
	}
	if !strings.Contains(body, "Too many requests") {
		t.Errorf("rate-limit response should explain the limit: %s", body)
	}
}
