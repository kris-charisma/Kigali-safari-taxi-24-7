// Package handler exposes the Kigali Safari Taxi 24/7 application as a Vercel
// serverless function. Vercel routes requests here via the rewrites in
// vercel.json and invokes the exported Handler.
package handler

import (
	"log/slog"
	"net/http"
	"os"
	"sync"

	"kigalisafaritaxi/internal/config"
	"kigalisafaritaxi/internal/handlers"
	"kigalisafaritaxi/internal/services"
	"kigalisafaritaxi/internal/web"
)

var (
	once    sync.Once
	app     http.Handler
	initErr error
)

// Handler serves every route through the regular application router.
func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(initialize)
	if initErr != nil {
		http.Error(w, "Service initialization failed", http.StatusInternalServerError)
		return
	}
	app.ServeHTTP(w, r)
}

func initialize() {
	cfg, err := config.Load()
	if err != nil {
		initErr = err
		return
	}

	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	var logHandler slog.Handler
	if cfg.IsProduction() {
		logHandler = slog.NewJSONHandler(os.Stdout, options)
	} else {
		logHandler = slog.NewTextHandler(os.Stdout, options)
	}
	logger := slog.New(logHandler)

	renderer, err := web.NewRenderer(cfg.TemplatesDir, !cfg.IsProduction())
	if err != nil {
		initErr = err
		return
	}

	bookings := services.NewBookingStore(cfg.BookingsFile)
	csrf := services.NewCSRFManager(cfg.CSRFSecret, cfg.SecureCookies)
	limiter := services.NewRateLimiter(cfg.BookingRateCount, cfg.BookingRateWindow)

	var mailer *services.Mailer
	if cfg.SMTPEnabled {
		mailer = services.NewMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTo)
	}

	application, err := handlers.New(cfg, renderer, bookings, csrf, limiter, mailer, logger)
	if err != nil {
		initErr = err
		return
	}
	app = application.Routes()
}
