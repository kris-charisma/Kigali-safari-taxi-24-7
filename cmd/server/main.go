package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	siteassets "kigalisafaritaxi"
	"kigalisafaritaxi/internal/config"
	"kigalisafaritaxi/internal/handlers"
	"kigalisafaritaxi/internal/services"
	"kigalisafaritaxi/internal/web"
)

func main() {
	logger := newLogger()
	if err := run(logger); err != nil {
		logger.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger = logger.With("service", "kigali-safari-taxi", "env", cfg.Environment)
	if cfg.CSRFSecretSource == "platform" {
		logger.Warn("CSRF_SECRET is not set; using a key derived from the hosting project ID. Set CSRF_SECRET to control it explicitly.")
	} else if cfg.GeneratedCSRFSecret {
		logger.Warn("CSRF_SECRET was not set; using an ephemeral development key. Sessions will reset on restart.")
	}

	renderer, staticFS, err := newAssetLoader(cfg)
	if err != nil {
		return err
	}

	bookings := services.NewBookingStore(cfg.BookingsFile)
	defer func() {
		if err := bookings.Close(); err != nil {
			logger.Error("close booking store", "error", err)
		}
	}()

	csrf := services.NewCSRFManager(cfg.CSRFSecret, cfg.SecureCookies)
	limiter := services.NewRateLimiter(cfg.BookingRateCount, cfg.BookingRateWindow)

	var mailer *services.Mailer
	if cfg.SMTPEnabled {
		mailer = services.NewMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTo)
		logger.Info("booking email notifications enabled", "smtp_host", cfg.SMTPHost, "to", cfg.SMTPTo)
	} else {
		logger.Warn("SMTP is not configured; booking submissions will be saved but no notification email will be sent")
	}

	app, err := handlers.New(cfg, renderer, bookings, csrf, limiter, mailer, logger)
	if err != nil {
		return err
	}
	if staticFS != nil {
		app.UseStaticFS(staticFS)
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", server.Addr, "site_url", cfg.SiteURL)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case err := <-serverErrors:
		return err
	case <-shutdownSignal.Done():
		logger.Info("shutdown requested")
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		if closeErr := server.Close(); closeErr != nil {
			logger.Error("force close failed", "error", closeErr)
		}
		return err
	}

	logger.Info("server stopped cleanly")
	return nil
}

// newAssetLoader picks where templates and static files come from. On Vercel
// only the compiled binary is guaranteed to ship, so the embedded copies are
// used there; everywhere else the repository checkout is read from disk, which
// keeps live template and CSS reloading in development.
func newAssetLoader(cfg config.Config) (*web.Renderer, fs.FS, error) {
	if os.Getenv("VERCEL") != "" {
		renderer, err := web.NewRendererFS(siteassets.TemplatesFS(), false)
		if err != nil {
			return nil, nil, err
		}
		return renderer, siteassets.StaticFS(), nil
	}
	renderer, err := web.NewRenderer(cfg.TemplatesDir, !cfg.IsProduction())
	if err != nil {
		return nil, nil, err
	}
	return renderer, nil, nil
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(strings.TrimSpace(os.Getenv("LOG_LEVEL"))) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	options := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
		handler = slog.NewJSONHandler(os.Stdout, options)
	} else {
		handler = slog.NewTextHandler(os.Stdout, options)
	}
	return slog.New(handler)
}
