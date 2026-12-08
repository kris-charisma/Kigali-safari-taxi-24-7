package validation

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"kigalisafaritaxi/internal/models"
)

const (
	MaxNameLength     = 100
	MaxPlaceLength    = 160
	MaxDetailsLength  = 2000
	MaxEmailLength    = 254
	MaxPassengers     = 20
	maxAdvanceBooking = 730 * 24 * time.Hour
)

// BookingInput keeps user-entered values in their presentation form so a form
// can be re-rendered without losing data after a validation failure.
type BookingInput struct {
	Pickup      string
	Destination string
	PickupDate  string
	PickupTime  string
	Passengers  string
	ServiceType string
	FullName    string
	Phone       string
	Email       string
	Details     string
	Consent     bool
	Company     string // Honeypot; must remain empty.
}

// Errors maps a field name to a safe, user-facing error message.
type Errors map[string]string

func (e Errors) Any() bool {
	return len(e) > 0
}

// Validate normalises the input and returns field-level errors.
func Validate(input *BookingInput, now time.Time, kigali *time.Location) Errors {
	input.Pickup = strings.TrimSpace(input.Pickup)
	input.Destination = strings.TrimSpace(input.Destination)
	input.PickupDate = strings.TrimSpace(input.PickupDate)
	input.PickupTime = strings.TrimSpace(input.PickupTime)
	input.Passengers = strings.TrimSpace(input.Passengers)
	input.ServiceType = strings.TrimSpace(input.ServiceType)
	input.FullName = strings.TrimSpace(input.FullName)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = strings.TrimSpace(input.Email)
	input.Details = strings.TrimSpace(input.Details)

	errs := Errors{}

	validateLength(&errs, "pickup", input.Pickup, 2, MaxPlaceLength, "Enter a pickup location.")
	validateLength(&errs, "destination", input.Destination, 2, MaxPlaceLength, "Enter a destination.")
	validateLength(&errs, "full_name", input.FullName, 2, MaxNameLength, "Enter your full name.")

	if input.Pickup != "" && input.Destination != "" && strings.EqualFold(input.Pickup, input.Destination) {
		errs["destination"] = "Destination must be different from the pickup location."
	}

	validateDate(errs, input, now, kigali)
	validateTime(errs, input)
	validatePassengers(errs, input)
	validateServiceType(errs, input)

	if err := validatePhone(input.Phone); err != nil {
		errs["phone"] = err.Error()
	}

	if input.Email != "" {
		if len(input.Email) > MaxEmailLength {
			errs["email"] = "Email address is too long."
		} else if addr, err := mail.ParseAddress(input.Email); err != nil || addr.Address != input.Email {
			errs["email"] = "Enter a valid email address."
		}
	}

	if len(input.Details) > MaxDetailsLength {
		errs["details"] = fmt.Sprintf("Please keep additional details under %d characters.", MaxDetailsLength)
	}

	if !input.Consent {
		errs["consent"] = "Please agree to be contacted about this request."
	}

	if input.Company != "" {
		errs["form"] = "We could not verify this submission. Please contact us on WhatsApp."
	}

	return errs
}

func validateLength(errs *Errors, field, value string, min, max int, emptyMessage string) {
	switch {
	case value == "":
		(*errs)[field] = emptyMessage
	case len([]rune(value)) < min:
		(*errs)[field] = "This value is too short."
	case len([]rune(value)) > max:
		(*errs)[field] = fmt.Sprintf("Please keep this under %d characters.", max)
	}
}

func validateDate(errs Errors, input *BookingInput, now time.Time, kigali *time.Location) {
	if input.PickupDate == "" {
		errs["pickup_date"] = "Choose a pickup date."
		return
	}

	date, err := time.ParseInLocation("2006-01-02", input.PickupDate, kigali)
	if err != nil {
		errs["pickup_date"] = "Enter a valid pickup date."
		return
	}

	today := time.Date(now.In(kigali).Year(), now.In(kigali).Month(), now.In(kigali).Day(), 0, 0, 0, 0, kigali)
	if date.Before(today) {
		errs["pickup_date"] = "Pickup date cannot be in the past."
		return
	}
	if date.After(today.AddDate(0, 0, int(maxAdvanceBooking.Hours()/24))) {
		errs["pickup_date"] = "Please choose a date within the next two years."
	}
}

func validateTime(errs Errors, input *BookingInput) {
	if input.PickupTime == "" {
		errs["pickup_time"] = "Choose a pickup time."
		return
	}
	if _, err := time.Parse("15:04", input.PickupTime); err != nil {
		errs["pickup_time"] = "Enter a valid pickup time."
	}
}

func validatePassengers(errs Errors, input *BookingInput) {
	if input.Passengers == "" {
		errs["passengers"] = "Enter the number of passengers."
		return
	}
	passengers, err := strconv.Atoi(input.Passengers)
	if err != nil || passengers < 1 || passengers > MaxPassengers {
		errs["passengers"] = fmt.Sprintf("Enter 1–%d passengers. For a larger group, contact us on WhatsApp.", MaxPassengers)
	}
}

func validateServiceType(errs Errors, input *BookingInput) {
	if input.ServiceType == "" {
		errs["service_type"] = "Choose a service type."
		return
	}
	for _, service := range models.ServiceTypes {
		if input.ServiceType == service {
			return
		}
	}
	errs["service_type"] = "Choose one of the listed service types."
}

func validatePhone(value string) error {
	if value == "" {
		return fmt.Errorf("Enter your phone or WhatsApp number.")
	}
	if len(value) < 7 || len(value) > 24 {
		return fmt.Errorf("Enter a valid phone or WhatsApp number.")
	}
	if strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	digits := 0
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			continue
		default:
			return fmt.Errorf("Use only digits, spaces, brackets, dots and a leading +.")
		}
	}
	if digits < 7 || digits > 15 {
		return fmt.Errorf("Enter a valid phone or WhatsApp number, including the country code.")
	}
	return nil
}

// PickupDateTime combines the independently selected date and time in Rwanda
// time. The caller should validate first.
func PickupDateTime(dateValue, timeValue string, kigali *time.Location) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04", dateValue+" "+timeValue, kigali)
}

// TodayInput returns the minimum date accepted by the native date input.
func TodayInput(now time.Time, kigali *time.Location) string {
	return now.In(kigali).Format("2006-01-02")
}
