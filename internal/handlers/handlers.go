package handlers

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"kigalisafaritaxi/internal/config"
	"kigalisafaritaxi/internal/middleware"
	"kigalisafaritaxi/internal/models"
	"kigalisafaritaxi/internal/services"
	"kigalisafaritaxi/internal/validation"
	"kigalisafaritaxi/internal/web"
)

const (
	pageHome  = "home"
	pageError = "error"

	referencePattern = `^KST-[0-9]{8}-[A-Z0-9]{5}$`
	maxBookingBody   = 64 << 10
)

var validReference = regexp.MustCompile(referencePattern)

type Handlers struct {
	cfg      config.Config
	renderer *web.Renderer
	bookings *services.BookingStore
	csrf     *services.CSRFManager
	limiter  *services.RateLimiter
	mailer   *services.Mailer
	logger   *slog.Logger
	kigali   *time.Location
	now      func() time.Time
	staticFS fs.FS
}

func New(
	cfg config.Config,
	renderer *web.Renderer,
	bookings *services.BookingStore,
	csrf *services.CSRFManager,
	limiter *services.RateLimiter,
	mailer *services.Mailer,
	logger *slog.Logger,
) (*Handlers, error) {
	kigali, err := time.LoadLocation("Africa/Kigali")
	if err != nil {
		return nil, fmt.Errorf("load Africa/Kigali timezone: %w", err)
	}
	return &Handlers{
		cfg:      cfg,
		renderer: renderer,
		bookings: bookings,
		csrf:     csrf,
		limiter:  limiter,
		mailer:   mailer,
		logger:   logger,
		kigali:   kigali,
		now:      time.Now,
	}, nil
}

// Routes returns the complete application router with middleware applied.
func (h *Handlers) Routes() http.Handler {
	router := chi.NewRouter()

	// Let crawlers and monitoring tools issue HEAD requests against the GET
	// routes without each handler having to register twice.
	router.Use(chimiddleware.GetHead)
	router.Use(middleware.RequestID)
	router.Use(middleware.Recoverer(h.logger))
	router.Use(middleware.RequestLogger(h.logger))
	router.Use(chimiddleware.Compress(5))
	router.Use(middleware.SecurityHeaders(h.cfg.SecureCookies))
	router.Use(middleware.ClientIP(h.cfg.TrustProxy))

	router.Get("/", h.Home)
	for _, landing := range landingPages {
		landing := landing
		router.Get("/"+landing.slug, func(w http.ResponseWriter, r *http.Request) {
			h.renderLanding(w, r, landing)
		})
	}
	router.Post("/booking", h.BookingPost)
	router.Get("/robots.txt", h.Robots)
	router.Get("/sitemap.xml", h.Sitemap)
	router.Get("/google2d37166814c84b4b.html", h.GoogleSiteVerification)
	router.Get("/healthz", h.Health)
	router.Get("/readyz", h.Health)
	router.Get("/favicon.ico", h.Favicon)
	router.Get("/favicon.svg", h.FaviconSVG)
	router.Get("/apple-touch-icon.png", h.AppleIcon)
	router.Get("/static/*", h.Static)

	router.NotFound(h.NotFound)

	return router
}

func (h *Handlers) Home(w http.ResponseWriter, r *http.Request) {
	token, err := h.csrf.Token(w, r)
	if err != nil {
		h.serverError(w, r, "Could not prepare the booking form", err)
		return
	}

	reference := strings.TrimSpace(r.URL.Query().Get("ref"))
	received := r.URL.Query().Get("booking") == "received" && validReference.MatchString(reference)
	if r.URL.Query().Get("booking") == "received" && !validReference.MatchString(reference) {
		received = false
	}

	values := validation.BookingInput{
		Passengers:  "1",
		ServiceType: "Airport Transfer",
	}
	data := h.pageData(r, pageHome, "Kigali Safari Taxi 24/7 | Private Transfers & Safari Transportation in Rwanda",
		"Reliable private airport transfers, Kigali city transportation and safari journeys across Rwanda. Travel with a professional local driver, available 24/7.")
	data.Form = h.formState(values, nil, "", token)
	data.BookingReceived = received
	data.BookingReference = reference
	data.FAQs = models.FAQs
	data.Testimonials = []models.Testimonial{}

	if schema, err := h.homeSchema(); err == nil {
		data.JSONLD = schema
	} else {
		h.logger.Error("build structured data", "error", err)
	}

	if err := h.renderer.RenderPage(w, pageHome, data); err != nil {
		h.logger.Error("render home", "error", err)
	}
}

func (h *Handlers) BookingPost(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	r.Body = http.MaxBytesReader(w, r.Body, maxBookingBody)
	if err := r.ParseForm(); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.respondBooking(w, r, http.StatusRequestEntityTooLarge, validation.BookingInput{}, nil,
				"That request is too large. Please shorten the additional details and try again.", "")
			return
		}
		h.respondBooking(w, r, http.StatusBadRequest, validation.BookingInput{}, nil,
			"We could not read that form. Please refresh the page and try again.", "")
		return
	}

	input := bookingInputFromForm(r)
	ip := middleware.ClientIPFromContext(r.Context())
	if ip == "" {
		ip = "unknown"
	}
	if !h.limiter.Allow(ip) {
		middleware.RetryAfterHeader(w, h.limiter.RetryAfter())
		h.respondBooking(w, r, http.StatusTooManyRequests, input, nil,
			"Too many requests have been sent from this connection. Please wait a few minutes or contact us directly on WhatsApp.", "")
		return
	}

	if !sameOrigin(r) {
		h.logger.Warn("cross-origin booking attempt", "request_id", middleware.RequestIDFromContext(r.Context()))
		h.respondBooking(w, r, http.StatusForbidden, input, nil,
			"We could not verify this submission. Please refresh the page and try again.", "")
		return
	}

	token := r.PostFormValue("_csrf")
	if err := h.csrf.Verify(r, token); err != nil {
		h.respondBooking(w, r, http.StatusForbidden, input, nil,
			"Your form session has expired. Please refresh the page, review your details and submit again.", "")
		return
	}

	errs := validation.Validate(&input, h.now(), h.kigali)
	general := ""
	if formError, ok := errs["form"]; ok {
		general = formError
		delete(errs, "form")
	}
	if errs.Any() || general != "" {
		h.respondBooking(w, r, http.StatusUnprocessableEntity, input, errs, general, "")
		return
	}

	if !h.csrf.Consume(token) {
		h.respondBooking(w, r, http.StatusConflict, input, nil,
			"It looks like this request has already been received. You can send a new request below if your plans have changed.", "")
		return
	}

	pickupAt, err := validation.PickupDateTime(input.PickupDate, input.PickupTime, h.kigali)
	if err != nil {
		h.csrf.Release(token)
		h.respondBooking(w, r, http.StatusUnprocessableEntity, input, validation.Errors{
			"pickup_date": "Enter a valid pickup date.",
			"pickup_time": "Enter a valid pickup time.",
		}, "", "")
		return
	}

	reference, err := services.NewBookingID(h.now().In(h.kigali))
	if err != nil {
		h.csrf.Release(token)
		h.serverError(w, r, "Could not create a booking reference", err)
		return
	}

	passengers, _ := strconv.Atoi(input.Passengers)
	request := models.BookingRequest{
		ID:            reference,
		Status:        "pending_confirmation",
		CreatedAt:     h.now().UTC(),
		Pickup:        input.Pickup,
		Destination:   input.Destination,
		PickupDate:    input.PickupDate,
		PickupTime:    input.PickupTime,
		PickupAt:      pickupAt,
		Passengers:    passengers,
		ServiceType:   input.ServiceType,
		FullName:      input.FullName,
		Phone:         input.Phone,
		Email:         input.Email,
		Details:       input.Details,
		Source:        "website",
		SchemaVersion: 1,
	}

	if err := h.bookings.Save(&request); err != nil {
		h.csrf.Release(token)
		h.logger.Error("save booking request",
			"request_id", middleware.RequestIDFromContext(r.Context()),
			"error", err,
		)
		h.respondBooking(w, r, http.StatusInternalServerError, input, nil,
			"We could not save your request just now. Please try again, or contact us directly on WhatsApp so we do not miss your journey.", "")
		return
	}

	h.logger.Info("booking request received",
		"booking_id", reference,
		"service_type", request.ServiceType,
		"passengers", request.Passengers,
		"pickup_date", request.PickupDate,
	)

	// Email notification is best-effort: a delivery failure must never break
	// the user-facing booking confirmation.
	if h.mailer != nil {
		if err := h.mailer.SendBookingNotification(&request); err != nil {
			h.logger.Error("send booking notification email",
				"booking_id", reference,
				"error", err,
			)
		} else {
			h.logger.Info("booking notification email sent",
				"booking_id", reference,
			)
		}
	}

	token, _ = h.csrf.Token(w, r)
	data := h.pageData(r, pageHome, "Kigali Safari Taxi 24/7 | Private Transfers & Safari Transportation in Rwanda",
		"Reliable private airport transfers, Kigali city transportation and safari journeys across Rwanda.")
	data.Form = h.formState(input, nil, "", token)
	data.BookingReceived = true
	data.BookingReference = reference

	if middleware.IsHTMX(r) {
		if err := h.renderer.RenderPartialStatus(w, http.StatusOK, "booking-success", data); err != nil {
			h.logger.Error("render booking success partial", "error", err, "request_id", middleware.RequestIDFromContext(r.Context()))
		}
		return
	}

	redirectURL := "/?booking=received&ref=" + url.QueryEscape(reference) + "#booking"
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}

func (h *Handlers) Robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /healthz\nDisallow: /readyz\n\nSitemap: %s/sitemap.xml\n", h.cfg.SiteURL)
}

func (h *Handlers) Sitemap(w http.ResponseWriter, r *http.Request) {
	type urlEntry struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	type urlSet struct {
		XMLName xml.Name   `xml:"urlset"`
		Xmlns   string     `xml:"xmlns,attr"`
		URLs    []urlEntry `xml:"url"`
	}

	site := strings.TrimRight(h.cfg.SiteURL, "/")
	lastmod := h.now().In(h.kigali).Format("2006-01-02")
	urls := make([]urlEntry, 0, 1+len(landingPages))
	urls = append(urls, urlEntry{Loc: site + "/", LastMod: lastmod})
	for _, landing := range landingPages {
		urls = append(urls, urlEntry{Loc: site + "/" + landing.slug, LastMod: lastmod})
	}
	set := urlSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if err := xml.NewEncoder(w).Encode(set); err != nil {
		h.logger.Error("encode sitemap", "error", err)
	}
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":              "ok",
		"time":                h.now().UTC().Format(time.RFC3339),
		"email_notifications": h.mailer != nil,
	})
}

func (h *Handlers) NotFound(w http.ResponseWriter, r *http.Request) {
	data := h.pageData(r, "", "Page Not Found | Kigali Safari Taxi 24/7",
		"The page you were looking for could not be found.")
	data.ErrorCode = http.StatusNotFound
	data.ErrorTitle = "That road leads nowhere."
	data.ErrorMessage = "The page you were looking for may have moved. Head back to the homepage or contact our team and we’ll point you in the right direction."
	if err := h.renderer.RenderPageStatus(w, http.StatusNotFound, pageError, data); err != nil {
		h.logger.Error("render not found", "error", err)
	}
}

func (h *Handlers) Favicon(w http.ResponseWriter, r *http.Request) {
	h.serveSpecificFile(w, r, "favicon.ico", "image/x-icon")
}

// GoogleSiteVerification serves the Google Search Console ownership file from
// the site root, where Google expects it.
func (h *Handlers) GoogleSiteVerification(w http.ResponseWriter, r *http.Request) {
	h.serveSpecificFile(w, r, "google2d37166814c84b4b.html", "text/html; charset=utf-8")
}

func (h *Handlers) FaviconSVG(w http.ResponseWriter, r *http.Request) {
	h.serveSpecificFile(w, r, "favicon.svg", "image/svg+xml")
}

func (h *Handlers) AppleIcon(w http.ResponseWriter, r *http.Request) {
	h.serveSpecificFile(w, r, "apple-touch-icon.png", "image/png")
}

// UseStaticFS switches /static/* and the favicon handlers to an embedded
// filesystem, used when the binary ships without the repository checkout.
func (h *Handlers) UseStaticFS(fsys fs.FS) {
	h.staticFS = fsys
}

func (h *Handlers) Static(w http.ResponseWriter, r *http.Request) {
	relative := strings.TrimPrefix(r.URL.Path, "/static/")
	cleaned := strings.TrimPrefix(path.Clean("/"+relative), "/")
	if cleaned == "" || cleaned == "." || strings.HasPrefix(cleaned, "..") {
		h.NotFound(w, r)
		return
	}

	ext := strings.ToLower(path.Ext(cleaned))
	switch ext {
	case ".avif", ".webp", ".jpg", ".jpeg", ".png", ".svg", ".woff2", ".ico":
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case ".css", ".js":
		w.Header().Set("Cache-Control", "public, max-age=3600")
	default:
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if h.staticFS != nil {
		info, err := fs.Stat(h.staticFS, cleaned)
		if err != nil || info.IsDir() {
			h.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, h.staticFS, cleaned)
		return
	}

	root, err := filepath.Abs(h.cfg.StaticDir)
	if err != nil {
		h.serverError(w, r, "Could not read static directory", err)
		return
	}
	fullPath := filepath.Join(root, filepath.FromSlash(cleaned))
	inside, err := filepath.Rel(root, fullPath)
	if err != nil || strings.HasPrefix(inside, "..") {
		h.NotFound(w, r)
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		h.NotFound(w, r)
		return
	}

	http.ServeFile(w, r, fullPath)
}

func (h *Handlers) serveSpecificFile(w http.ResponseWriter, r *http.Request, name, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=604800")

	if h.staticFS != nil {
		info, err := fs.Stat(h.staticFS, name)
		if err != nil || info.IsDir() {
			h.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, h.staticFS, name)
		return
	}

	filePath := filepath.Join(h.cfg.StaticDir, name)
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		h.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (h *Handlers) pageData(r *http.Request, currentPage, title, description string) web.PageData {
	return h.pageDataFor(r, currentPage, "/", title, description)
}

// pageDataFor builds the shared template data with an explicit canonical path
// so secondary pages are indexed under their own URL rather than the homepage.
func (h *Handlers) pageDataFor(r *http.Request, currentPage, canonicalPath, title, description string) web.PageData {
	site := strings.TrimRight(h.cfg.SiteURL, "/")
	if canonicalPath == "" || canonicalPath == "/" {
		canonicalPath = "/"
	} else {
		canonicalPath = "/" + strings.TrimLeft(canonicalPath, "/")
	}

	whatsAppMessage := url.QueryEscape("Hello Kigali Safari Taxi 24/7, I would like to request a transfer.")
	phone := strings.TrimSpace(h.cfg.PhoneE164)

	return web.PageData{
		Title:        title,
		Description:  description,
		CanonicalURL: site + canonicalPath,
		OGImageURL:   site + "/static/img/og-cover.jpg",
		CurrentPage:  currentPage,
		CSPNonce:     middleware.NonceFromContext(r.Context()),
		Year:         h.now().In(h.kigali).Year(),
		Testimonials: []models.Testimonial{},
		Business: web.Business{
			Name:               "Kigali Safari Taxi 24/7",
			PhoneDisplay:       h.cfg.PhoneDisplay,
			PhoneHref:          phone,
			WhatsAppURL:        "https://wa.me/" + h.cfg.WhatsAppNumber + "?text=" + whatsAppMessage,
			WhatsAppBookingURL: "https://wa.me/" + h.cfg.WhatsAppNumber + "?text=" + whatsAppMessage,
			Email:              h.cfg.Email,
			EmailHref:          "mailto:" + h.cfg.Email,
			Location:           "Kigali, Rwanda",
			Hours:              "Open 24 hours, 7 days a week",
			GoogleReviewsURL:   h.cfg.GoogleReviewsURL,
		},
	}
}

func (h *Handlers) formState(values validation.BookingInput, errs validation.Errors, general, token string) web.BookingForm {
	if errs == nil {
		errs = validation.Errors{}
	}
	return web.BookingForm{
		Values:       values,
		Errors:       errs,
		GeneralError: general,
		Token:        token,
		ServiceTypes: models.ServiceTypes,
		MinDate:      validation.TodayInput(h.now(), h.kigali),
	}
}

func (h *Handlers) respondBooking(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	values validation.BookingInput,
	errs validation.Errors,
	general, token string,
) {
	if token == "" {
		var err error
		token, err = h.csrf.Token(w, r)
		if err != nil {
			h.serverError(w, r, "Could not prepare a secure form", err)
			return
		}
	}

	data := h.pageData(r, pageHome, "Kigali Safari Taxi 24/7 | Private Transfers & Safari Transportation in Rwanda",
		"Reliable private airport transfers, Kigali city transportation and safari journeys across Rwanda.")
	data.Form = h.formState(values, errs, general, token)
	data.FAQs = models.FAQs
	data.Testimonials = []models.Testimonial{}
	if schema, err := h.homeSchema(); err == nil {
		data.JSONLD = schema
	}

	if middleware.IsHTMX(r) {
		if err := h.renderer.RenderPartialStatus(w, status, "booking-form", data); err != nil {
			h.logger.Error("render booking form partial", "error", err, "request_id", middleware.RequestIDFromContext(r.Context()))
		}
		return
	}
	if err := h.renderer.RenderPageStatus(w, status, pageHome, data); err != nil {
		h.logger.Error("render booking error page", "error", err, "request_id", middleware.RequestIDFromContext(r.Context()))
	}
}

func (h *Handlers) serverError(w http.ResponseWriter, r *http.Request, publicMessage string, err error) {
	h.logger.Error("request failed",
		"request_id", middleware.RequestIDFromContext(r.Context()),
		"error", err,
	)
	data := h.pageData(r, "", "Something Went Wrong | Kigali Safari Taxi 24/7",
		"We could not complete that request.")
	data.ErrorCode = http.StatusInternalServerError
	data.ErrorTitle = "A brief detour."
	data.ErrorMessage = publicMessage + ". Please try again, or contact us directly and our team will help."
	if renderErr := h.renderer.RenderPageStatus(w, http.StatusInternalServerError, pageError, data); renderErr != nil {
		h.logger.Error("render server error page", "error", renderErr)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func bookingInputFromForm(r *http.Request) validation.BookingInput {
	return validation.BookingInput{
		Pickup:      r.PostFormValue("pickup"),
		Destination: r.PostFormValue("destination"),
		PickupDate:  r.PostFormValue("pickup_date"),
		PickupTime:  r.PostFormValue("pickup_time"),
		Passengers:  r.PostFormValue("passengers"),
		ServiceType: r.PostFormValue("service_type"),
		FullName:    r.PostFormValue("full_name"),
		Phone:       r.PostFormValue("phone"),
		Email:       r.PostFormValue("email"),
		Details:     r.PostFormValue("details"),
		Consent:     r.PostFormValue("consent") == "on" || r.PostFormValue("consent") == "true" || r.PostFormValue("consent") == "1",
		Company:     r.PostFormValue("company_website"),
	}
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func faqSchemaItems(faqs []models.FAQ) []map[string]any {
	items := make([]map[string]any, 0, len(faqs))
	for _, faq := range faqs {
		items = append(items, map[string]any{
			"@type": "Question",
			"name":  faq.Question,
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  faq.Answer,
			},
		})
	}
	return items
}

// businessSchema builds the LocalBusiness node shared by the homepage and the
// service landing pages so every page identifies the same business entity.
func (h *Handlers) businessSchema(site string) map[string]any {
	serviceList := make([]map[string]any, 0, len(models.ServiceTypes))
	for _, service := range models.ServiceTypes {
		serviceList = append(serviceList, map[string]any{
			"@type":       "Offer",
			"itemOffered": map[string]any{"@type": "Service", "name": service},
		})
	}

	business := map[string]any{
		"@type":          "LocalBusiness",
		"@id":            site + "/#business",
		"name":           "Kigali Safari Taxi 24/7",
		"additionalType": "https://schema.org/TaxiService",
		"url":            site + "/",
		"image":          site + "/static/img/og-cover.jpg",
		"logo":           site + "/static/img/favicon-512.png",
		"description":    "Private airport transfers, taxi services and safari transportation in Kigali and across Rwanda. Available 24 hours a day, 7 days a week.",
		"telephone":      h.cfg.PhoneE164,
		"email":          h.cfg.Email,
		"areaServed": []any{
			map[string]any{"@type": "City", "name": "Kigali"},
			map[string]any{"@type": "Country", "name": "Rwanda"},
		},
		"address": map[string]any{
			"@type":           "PostalAddress",
			"addressLocality": "Kigali",
			"addressCountry":  "RW",
		},
		"geo": map[string]any{
			"@type":     "GeoCoordinates",
			"latitude":  h.cfg.BusinessLatitude,
			"longitude": h.cfg.BusinessLongitude,
		},
		"openingHoursSpecification": []any{
			map[string]any{
				"@type":     "OpeningHoursSpecification",
				"dayOfWeek": []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
				"opens":     "00:00",
				"closes":    "23:59",
			},
		},
		"hasOfferCatalog": map[string]any{
			"@type":           "OfferCatalog",
			"name":            "Private transportation services",
			"itemListElement": serviceList,
		},
	}
	// sameAs is emitted only when genuine, verifiable profile URLs are
	// configured; we never publish unverified entity links.
	if len(h.cfg.SocialProfiles) > 0 {
		business["sameAs"] = h.cfg.SocialProfiles
	}
	return business
}

func (h *Handlers) homeSchema() (template.JS, error) {
	site := strings.TrimRight(h.cfg.SiteURL, "/")

	graph := []any{
		h.businessSchema(site),
		map[string]any{
			"@type":      "WebSite",
			"@id":        site + "/#website",
			"url":        site + "/",
			"name":       "Kigali Safari Taxi 24/7",
			"inLanguage": "en",
			"publisher":  map[string]any{"@id": site + "/#business"},
		},
		map[string]any{
			"@type":      "FAQPage",
			"@id":        site + "/#faq",
			"mainEntity": faqSchemaItems(models.FAQs),
		},
	}

	return web.JSONLD(map[string]any{
		"@context": "https://schema.org",
		"@graph":   graph,
	})
}
