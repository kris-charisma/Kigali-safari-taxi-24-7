package services

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kigalisafaritaxi/internal/models"
)

// BookingStore appends requests as JSON Lines. The file is created with
// owner-only permissions and is deliberately not exposed by the web server.
type BookingStore struct {
	mu   sync.Mutex
	path string
	file *os.File
}

func NewBookingStore(path string) *BookingStore {
	return &BookingStore{path: path}
}

// Save persists a booking request synchronously before returning success.
func (s *BookingStore) Save(request *models.BookingRequest) error {
	line, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("marshal booking: %w", err)
	}
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file == nil {
		if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
			return fmt.Errorf("create bookings directory: %w", err)
		}
		file, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("open bookings file: %w", err)
		}
		s.file = file
	}

	if _, err := s.file.Write(line); err != nil {
		return fmt.Errorf("write booking: %w", err)
	}
	if err := s.file.Sync(); err != nil {
		return fmt.Errorf("sync booking: %w", err)
	}
	return nil
}

func (s *BookingStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	return err
}

// NewBookingID creates a short, non-sequential reference for guest support.
func NewBookingID(now time.Time) (string, error) {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	random := make([]byte, 5)
	buf := make([]byte, 5)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate booking reference: %w", err)
	}
	for i := range random {
		random[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return "KST-" + now.UTC().Format("20060102") + "-" + string(random), nil
}
