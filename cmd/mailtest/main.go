// Command mailtest sends a sample booking notification using the same SMTP
// settings and code path as the website. Run it locally to see the exact
// error when booking emails fail to arrive.
//
// Usage (PowerShell):
//
//	$env:SMTP_HOST="smtp-relay.brevo.com"
//	$env:SMTP_PORT="587"
//	$env:SMTP_USERNAME="<brevo login>"
//	$env:SMTP_PASSWORD="<brevo smtp key>"
//	$env:SMTP_FROM="kigalisafaritaxi@gmail.com"
//	$env:SMTP_TO="kigalisafaritaxi@gmail.com"
//	go run ./cmd/mailtest
package main

import (
	"fmt"
	"os"
	"time"

	"kigalisafaritaxi/internal/config"
	"kigalisafaritaxi/internal/models"
	"kigalisafaritaxi/internal/services"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "CONFIG ERROR:", err)
		os.Exit(1)
	}
	if !cfg.SMTPEnabled {
		fmt.Fprintln(os.Stderr, "SMTP is incomplete. Required: SMTP_HOST, SMTP_USERNAME, SMTP_PASSWORD, SMTP_TO (and ideally SMTP_FROM).")
		os.Exit(1)
	}

	request := &models.BookingRequest{
		ID:          "KST-TEST-0001",
		Status:      "test",
		CreatedAt:   time.Now(),
		Pickup:      "Kigali International Airport",
		Destination: "Kigali Marriott Hotel",
		PickupDate:  time.Now().AddDate(0, 0, 1).Format("2006-01-02"),
		PickupTime:  "14:30",
		PickupAt:    time.Now().Add(24 * time.Hour),
		Passengers:  2,
		ServiceType: "Airport Transfer",
		FullName:    "SMTP Test",
		Phone:       "+250788000000",
		Email:       "test@example.com",
		Details:     "This is a test email sent by cmd/mailtest. If you can read this, booking notifications work.",
	}

	fmt.Printf("SMTP host: %s:%s\n", cfg.SMTPHost, cfg.SMTPPort)
	fmt.Printf("Username : %s\n", cfg.SMTPUsername)
	fmt.Printf("From     : %s\n", cfg.SMTPFrom)
	fmt.Printf("To       : %s\n", cfg.SMTPTo)
	fmt.Println("Sending test email...")

	mailer := services.NewMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTo)
	if err := mailer.SendBookingNotification(request); err != nil {
		fmt.Fprintln(os.Stderr, "\nSEND FAILED:", err)
		os.Exit(1)
	}

	fmt.Println("\nSUCCESS: the SMTP server accepted the message. Check the inbox (and Spam).")
}
