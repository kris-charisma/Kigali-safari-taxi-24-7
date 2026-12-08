package validation

import (
	"strings"
	"testing"
	"time"
)

func testLocation() *time.Location {
	return time.FixedZone("CAT", 2*60*60)
}

func validInput() BookingInput {
	return BookingInput{
		Pickup:      "Kigali International Airport",
		Destination: "Volcanoes National Park",
		PickupDate:  "2026-12-09",
		PickupTime:  "09:30",
		Passengers:  "2",
		ServiceType: "Airport Transfer",
		FullName:    "Aline Uwase",
		Phone:       "+250 788 474 424",
		Email:       "aline@example.com",
		Details:     "Flight WB 123, two suitcases.",
		Consent:     true,
	}
}

func TestValidateAcceptsAValidRequest(t *testing.T) {
	input := validInput()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, testLocation())

	errs := Validate(&input, now, testLocation())
	if errs.Any() {
		t.Fatalf("expected no validation errors, got %v", errs)
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, testLocation())

	tests := []struct {
		name   string
		change func(*BookingInput)
		field  string
	}{
		{"past date", func(in *BookingInput) { in.PickupDate = "2026-12-06" }, "pickup_date"},
		{"invalid date", func(in *BookingInput) { in.PickupDate = "09/12/2026" }, "pickup_date"},
		{"invalid time", func(in *BookingInput) { in.PickupTime = "25:99" }, "pickup_time"},
		{"same route", func(in *BookingInput) { in.Destination = strings.ToUpper(in.Pickup) }, "destination"},
		{"zero passengers", func(in *BookingInput) { in.Passengers = "0" }, "passengers"},
		{"too many passengers", func(in *BookingInput) { in.Passengers = "21" }, "passengers"},
		{"unknown service", func(in *BookingInput) { in.ServiceType = "Helicopter" }, "service_type"},
		{"short phone", func(in *BookingInput) { in.Phone = "123" }, "phone"},
		{"letters in phone", func(in *BookingInput) { in.Phone = "+250 CALL ME" }, "phone"},
		{"invalid email", func(in *BookingInput) { in.Email = "not-an-email" }, "email"},
		{"missing consent", func(in *BookingInput) { in.Consent = false }, "consent"},
		{"honeypot", func(in *BookingInput) { in.Company = "spam.example" }, "form"},
		{"empty name", func(in *BookingInput) { in.FullName = "" }, "full_name"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validInput()
			test.change(&input)

			errs := Validate(&input, now, testLocation())
			if _, ok := errs[test.field]; !ok {
				t.Fatalf("expected an error for %q, got %v", test.field, errs)
			}
		})
	}
}

func TestValidateAllowsFarFutureWithinTwoYears(t *testing.T) {
	input := validInput()
	input.PickupDate = "2028-12-05"
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, testLocation())

	errs := Validate(&input, now, testLocation())
	if _, ok := errs["pickup_date"]; ok {
		t.Fatalf("did not expect a date error, got %v", errs)
	}
}

func TestPickupDateTimeAndTodayInput(t *testing.T) {
	location := testLocation()
	pickup, err := PickupDateTime("2026-12-09", "09:30", location)
	if err != nil {
		t.Fatalf("PickupDateTime returned an error: %v", err)
	}
	if pickup.Location() != location {
		t.Fatalf("expected location %v, got %v", location, pickup.Location())
	}
	if got := pickup.Format("2006-01-02 15:04"); got != "2026-12-09 09:30" {
		t.Fatalf("unexpected pickup time %q", got)
	}

	now := time.Date(2026, 12, 7, 23, 55, 0, 0, location)
	if got := TodayInput(now, location); got != "2026-12-07" {
		t.Fatalf("unexpected minimum date %q", got)
	}
}
