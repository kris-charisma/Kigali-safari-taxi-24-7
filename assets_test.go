package kigalisafaritaxi

import (
	"io/fs"
	"testing"
)

func TestEmbeddedAssetsPresent(t *testing.T) {
	if _, err := fs.Stat(TemplatesFS(), "layouts/base.html"); err != nil {
		t.Fatalf("embedded layout missing: %v", err)
	}
	if _, err := fs.Stat(TemplatesFS(), "pages/home.html"); err != nil {
		t.Fatalf("embedded home page missing: %v", err)
	}
	if _, err := fs.Stat(StaticFS(), "css/app.css"); err != nil {
		t.Fatalf("embedded stylesheet missing: %v", err)
	}
}
