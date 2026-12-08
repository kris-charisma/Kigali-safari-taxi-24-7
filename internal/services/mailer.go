package services

import (
	"fmt"
	"net/smtp"
	"strings"
	"time"

	"kigalisafaritaxi/internal/models"
)

// Mailer sends booking-confirmation notifications over SMTP. It is safe for
// concurrent use because each Send opens its own connection.
type Mailer struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
	To       string
}

// NewMailer builds a Mailer from the provided SMTP settings.
func NewMailer(host, port, username, password, from, to string) *Mailer {
	return &Mailer{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		From:     from,
		To:       to,
	}
}

// SendBookingNotification emails the operations team whenever a new booking
// request is saved. It is non-fatal: any error is returned so the caller can
// log it without disrupting the user-facing booking flow.
func (m *Mailer) SendBookingNotification(req *models.BookingRequest) error {
	subject := fmt.Sprintf("New booking request %s — %s", req.ID, req.ServiceType)
	body := bookingEmailBody(req)

	return m.send(subject, body)
}

func (m *Mailer) send(subject, body string) error {
	to := strings.Split(m.To, ",")
	for i := range to {
		to[i] = strings.TrimSpace(to[i])
	}

	headers := map[string]string{
		"From":         m.From,
		"To":           strings.Join(to, ", "),
		"Subject":      subject,
		"MIME-Version": "1.0",
		"Content-Type": "text/plain; charset=utf-8",
	}

	var msg strings.Builder
	for k, v := range headers {
		msg.WriteString(k)
		msg.WriteString(": ")
		msg.WriteString(v)
		msg.WriteString("\r\n")
	}
	msg.WriteString("\r\n")
	msg.WriteString(body)

	auth := smtp.PlainAuth("", m.Username, m.Password, m.Host)
	addr := fmt.Sprintf("%s:%s", m.Host, m.Port)

	return sendMail(addr, auth, m.From, to, []byte(msg.String()), m.Host)
}

// sendMail dials the SMTP server and sends the message. The standard library's
// smtp.SendMail negotiates STARTTLS automatically when the server advertises it.
func sendMail(addr string, auth smtp.Auth, from string, to []string, msg []byte, host string) error {
	return smtp.SendMail(addr, auth, from, to, msg)
}

// bookingEmailBody renders a plain-text booking summary. Plain text keeps the
// message lightweight and maximises deliverability to mobile inboxes.
func bookingEmailBody(req *models.BookingRequest) string {
	pickup := "—"
	if !req.PickupAt.IsZero() {
		pickup = req.PickupAt.In(time.UTC).Format("2006-01-02 15:04 UTC")
	}

	var b strings.Builder
	b.WriteString("A new booking request has been submitted through the website.\r\n\r\n")
	fmt.Fprintf(&b, "Reference:     %s\r\n", req.ID)
	fmt.Fprintf(&b, "Service:       %s\r\n", req.ServiceType)
	fmt.Fprintf(&b, "Passengers:    %d\r\n", req.Passengers)
	fmt.Fprintf(&b, "Pickup:        %s\r\n", req.Pickup)
	fmt.Fprintf(&b, "Destination:   %s\r\n", req.Destination)
	fmt.Fprintf(&b, "Pickup date:   %s\r\n", req.PickupDate)
	fmt.Fprintf(&b, "Pickup time:   %s\r\n", req.PickupTime)
	fmt.Fprintf(&b, "Pickup (UTC):  %s\r\n", pickup)
	fmt.Fprintf(&b, "Name:          %s\r\n", req.FullName)
	fmt.Fprintf(&b, "Phone:         %s\r\n", req.Phone)
	if req.Email != "" {
		fmt.Fprintf(&b, "Email:         %s\r\n", req.Email)
	}
	if req.Details != "" {
		fmt.Fprintf(&b, "Details:       %s\r\n", req.Details)
	}
	b.WriteString("\r\nPlease review this request and confirm availability and pricing with the guest.")
	return b.String()
}

