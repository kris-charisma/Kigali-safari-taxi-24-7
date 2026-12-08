package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"kigalisafaritaxi/internal/models"
)

func TestBookingStoreAppendsJSONLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookings.jsonl")
	store := NewBookingStore(path)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close returned an error: %v", err)
		}
	})

	request := &models.BookingRequest{
		ID:            "KST-20261207-ABCDE",
		Status:        "pending_confirmation",
		CreatedAt:     time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC),
		Pickup:        "Kigali International Airport",
		Destination:   "Volcanoes National Park",
		PickupDate:    "2026-12-09",
		PickupTime:    "09:30",
		Passengers:    2,
		ServiceType:   "Airport Transfer",
		FullName:      "Aline Uwase",
		Phone:         "+250 788 474 424",
		Source:        "website",
		SchemaVersion: 1,
	}

	if err := store.Save(request); err != nil {
		t.Fatalf("Save returned an error: %v", err)
	}
	if err := store.Save(request); err != nil {
		t.Fatalf("second Save returned an error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read bookings file: %v", err)
	}

	lines := 0
	for _, line := range splitLines(data) {
		if len(line) == 0 {
			continue
		}
		lines++
		var saved models.BookingRequest
		if err := json.Unmarshal(line, &saved); err != nil {
			t.Fatalf("invalid JSON line: %v", err)
		}
		if saved.ID != request.ID || saved.Status != "pending_confirmation" {
			t.Fatalf("unexpected saved request: %+v", saved)
		}
	}
	if lines != 2 {
		t.Fatalf("expected 2 lines, got %d", lines)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat bookings file: %v", err)
	}
	// Windows does not model Unix permission bits; the secure OpenFile mode is
	// still applied on Unix-like deployments.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("booking file permissions are too open: %v", info.Mode().Perm())
	}
}

func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for index, char := range data {
		if char == '\n' {
			lines = append(lines, data[start:index])
			start = index + 1
		}
	}
	if start < len(data) {
		lines = append(lines, data[start:])
	}
	return lines
}

func TestNewBookingID(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	pattern := regexp.MustCompile(`^KST-20261207-[A-Z0-9]{5}$`)

	first, err := NewBookingID(now)
	if err != nil {
		t.Fatalf("NewBookingID returned an error: %v", err)
	}
	second, err := NewBookingID(now)
	if err != nil {
		t.Fatalf("NewBookingID returned an error: %v", err)
	}

	if !pattern.MatchString(first) {
		t.Fatalf("unexpected reference %q", first)
	}
	if first == second {
		t.Fatal("expected unique references")
	}
}
