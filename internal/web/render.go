package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"kigalisafaritaxi/internal/models"
	"kigalisafaritaxi/internal/validation"
)

// Business is the single source of contact information used by templates.
type Business struct {
	Name               string
	PhoneDisplay       string
	PhoneHref          string
	WhatsAppURL        string
	WhatsAppBookingURL string
	Email              string
	EmailHref          string
	Location           string
	Hours              string
	GoogleReviewsURL   string
}

// BookingForm is the state required to render either a clean or errored form.
type BookingForm struct {
	Values       validation.BookingInput
	Errors       validation.Errors
	GeneralError string
	Token        string
	ServiceTypes []string
	MinDate      string
}

// PageData is deliberately broad enough for the small set of public pages.
type PageData struct {
	Title            string
	Description      string
	CanonicalURL     string
	OGImageURL       string
	CurrentPage      string
	CSPNonce         string
	Business         Business
	Year             int
	Form             BookingForm
	BookingReceived  bool
	BookingReference string
	FAQs             []models.FAQ
	Testimonials     []models.Testimonial
	JSONLD           template.JS

	ErrorCode    int
	ErrorTitle   string
	ErrorMessage string
}

// Renderer owns the parsed template sets. Each page is parsed with the shared
// layout and partials so distinct pages can keep their own "content" block.
type Renderer struct {
	source   fs.FS
	dev      bool
	mu       sync.RWMutex
	loadMu   sync.Mutex
	pages    map[string]*template.Template
	partials *template.Template
	funcs    template.FuncMap
}

// NewRenderer loads templates from a directory on disk. Development mode
// re-parses templates on every request so edits are picked up live.
func NewRenderer(templatesDir string, dev bool) (*Renderer, error) {
	return NewRendererFS(os.DirFS(templatesDir), dev)
}

// NewRendererFS loads templates from any fs.FS implementation, such as an
// embedded filesystem shipped inside the binary.
func NewRendererFS(source fs.FS, dev bool) (*Renderer, error) {
	r := &Renderer{
		source: source,
		dev:    dev,
		pages:  make(map[string]*template.Template),
		funcs: template.FuncMap{
			"hasError": func(errs validation.Errors, field string) bool {
				_, ok := errs[field]
				return ok
			},
			"errorFor": func(errs validation.Errors, field string) string {
				return errs[field]
			},
			"selected": func(value, expected string) bool {
				return value == expected
			},
			"add": func(a, b int) int {
				return a + b
			},
		},
	}
	if err := r.load(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Renderer) load() error {
	basePaths, err := fs.Glob(r.source, "layouts/*.html")
	if err != nil {
		return fmt.Errorf("list layouts: %w", err)
	}
	if len(basePaths) == 0 {
		return fmt.Errorf("no layout templates found in layouts/")
	}

	partialPaths, err := fs.Glob(r.source, "partials/*.html")
	if err != nil {
		return fmt.Errorf("list partials: %w", err)
	}
	if len(partialPaths) == 0 {
		return fmt.Errorf("no partial templates found in partials/")
	}

	partials, err := template.New("partials").Funcs(r.funcs).ParseFS(r.source, partialPaths...)
	if err != nil {
		return fmt.Errorf("parse partials: %w", err)
	}

	pagePaths, err := fs.Glob(r.source, "pages/*.html")
	if err != nil {
		return fmt.Errorf("list pages: %w", err)
	}
	pages := make(map[string]*template.Template, len(pagePaths))
	for _, pagePath := range pagePaths {
		name := strings.TrimSuffix(path.Base(pagePath), path.Ext(pagePath))

		patterns := make([]string, 0, len(basePaths)+len(partialPaths)+1)
		patterns = append(patterns, basePaths...)
		patterns = append(patterns, partialPaths...)
		patterns = append(patterns, pagePath)
		parsed, err := template.New("base").Funcs(r.funcs).ParseFS(r.source, patterns...)
		if err != nil {
			return fmt.Errorf("parse page %s: %w", name, err)
		}
		pages[name] = parsed
	}

	// Swap the fully parsed sets only after every page succeeded, so a
	// development reload never exposes a partially built template map.
	r.mu.Lock()
	r.pages = pages
	r.partials = partials
	r.mu.Unlock()
	return nil
}

func (r *Renderer) maybeReload() error {
	if !r.dev {
		return nil
	}
	r.loadMu.Lock()
	defer r.loadMu.Unlock()
	return r.load()
}

// RenderPage safely renders a complete document into a buffer before sending.
func (r *Renderer) RenderPage(w http.ResponseWriter, page string, data PageData) error {
	return r.RenderPageStatus(w, http.StatusOK, page, data)
}

// RenderPageStatus renders a full document with an explicit HTTP status. The
// body is completed before any header is written, so a template failure cannot
// leave a truncated response.
func (r *Renderer) RenderPageStatus(w http.ResponseWriter, status int, page string, data PageData) error {
	if err := r.maybeReload(); err != nil {
		return err
	}
	r.mu.RLock()
	tmpl, ok := r.pages[page]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("page template %q not found", page)
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", data); err != nil {
		return fmt.Errorf("execute page %s: %w", page, err)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err := io.Copy(w, &buf)
	return err
}

// RenderPartial renders an HTMX fragment, including validation states.
func (r *Renderer) RenderPartial(w http.ResponseWriter, name string, data any) error {
	return r.RenderPartialStatus(w, http.StatusOK, name, data)
}

// RenderPartialStatus renders an HTMX fragment with an explicit HTTP status.
func (r *Renderer) RenderPartialStatus(w http.ResponseWriter, status int, name string, data any) error {
	if err := r.maybeReload(); err != nil {
		return err
	}
	r.mu.RLock()
	partials := r.partials
	r.mu.RUnlock()
	if partials == nil {
		return fmt.Errorf("partial templates are not loaded")
	}

	var buf bytes.Buffer
	if err := partials.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("execute partial %s: %w", name, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err := io.Copy(w, &buf)
	return err
}

// JSONLD renders safe structured data into a script tag without HTML escaping
// JSON syntax. The result is typed template.JS so html/template emits it
// verbatim inside <script> rather than quoting it as a JS string, which would
// turn the JSON-LD document into a top-level string. Input is generated
// exclusively from server-owned values, and <, > and & are escaped to
// prevent early script termination.
func JSONLD(values any) (template.JS, error) {
	encoded, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return "", err
	}
	encoded = bytes.ReplaceAll(encoded, []byte("<"), []byte("\\u003c"))
	encoded = bytes.ReplaceAll(encoded, []byte(">"), []byte("\\u003e"))
	encoded = bytes.ReplaceAll(encoded, []byte("&"), []byte("\\u0026"))
	return template.JS(encoded), nil
}
