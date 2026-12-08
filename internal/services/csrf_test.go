package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func csrfFixture(t *testing.T) (*CSRFManager, string, *http.Cookie) {
	t.Helper()

	manager := NewCSRFManager([]byte("test-secret-that-is-long-enough-123456"), false)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)

	token, err := manager.Token(recorder, request)
	if err != nil {
		t.Fatalf("Token returned an error: %v", err)
	}

	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %d", len(cookies))
	}
	if !cookies[0].HttpOnly {
		t.Fatal("expected an HttpOnly cookie")
	}
	if cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected SameSite value: %v", cookies[0].SameSite)
	}
	return manager, token, cookies[0]
}

func TestCSRFTokenVerifiesAndIsSingleUse(t *testing.T) {
	manager, token, cookie := csrfFixture(t)

	request := httptest.NewRequest(http.MethodPost, "/booking", nil)
	request.AddCookie(cookie)

	if err := manager.Verify(request, token); err != nil {
		t.Fatalf("Verify returned an error: %v", err)
	}
	if !manager.Consume(token) {
		t.Fatal("first Consume should succeed")
	}
	if manager.Consume(token) {
		t.Fatal("second Consume should fail")
	}
}

func TestCSRFReleaseAllowsRetry(t *testing.T) {
	manager, token, _ := csrfFixture(t)

	if !manager.Consume(token) {
		t.Fatal("first Consume should succeed")
	}
	manager.Release(token)
	if !manager.Consume(token) {
		t.Fatal("Consume after Release should succeed")
	}
}

func TestCSRFRejectsMissingOrInvalidToken(t *testing.T) {
	manager, token, cookie := csrfFixture(t)

	t.Run("missing token", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/booking", nil)
		request.AddCookie(cookie)
		if err := manager.Verify(request, ""); !errors.Is(err, ErrCSRFMissing) {
			t.Fatalf("expected ErrCSRFMissing, got %v", err)
		}
	})

	t.Run("missing cookie", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/booking", nil)
		if err := manager.Verify(request, token); !errors.Is(err, ErrCSRFMissing) {
			t.Fatalf("expected ErrCSRFMissing, got %v", err)
		}
	})

	t.Run("tampered token", func(t *testing.T) {
		tampered := token[:len(token)-1] + "x"
		if tampered == token {
			tampered = token[:len(token)-1] + "y"
		}
		request := httptest.NewRequest(http.MethodPost, "/booking", nil)
		request.AddCookie(cookie)
		if err := manager.Verify(request, tampered); !errors.Is(err, ErrCSRFInvalid) {
			t.Fatalf("expected ErrCSRFInvalid, got %v", err)
		}
	})

	t.Run("wrong shape", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/booking", nil)
		request.AddCookie(cookie)
		if err := manager.Verify(request, "onlyonepart"); !errors.Is(err, ErrCSRFInvalid) {
			t.Fatalf("expected ErrCSRFInvalid, got %v", err)
		}
	})
}

func TestCSRFTokensAreUnique(t *testing.T) {
	manager, first, cookie := csrfFixture(t)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(cookie)
	second, err := manager.Token(recorder, request)
	if err != nil {
		t.Fatalf("Token returned an error: %v", err)
	}
	if first == second {
		t.Fatal("expected unique tokens")
	}
	if strings.Count(second, ".") != 2 {
		t.Fatalf("unexpected token shape: %q", second)
	}
}
