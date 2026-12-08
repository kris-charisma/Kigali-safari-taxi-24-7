.PHONY: help dev build run test fmt css watch assets brand check

BINARY := server.exe
GO := go

help:
	@echo "Kigali Safari Taxi 24/7"
	@echo ""
	@echo "  make dev     Run the Go server with live template reloading"
	@echo "  make build   Build the production server binary"
	@echo "  make run     Build and start the server"
	@echo "  make test    Run the complete Go test suite"
	@echo "  make fmt     Format all Go source files"
	@echo "  make css     Compile and minify Tailwind CSS"
	@echo "  make watch   Recompile Tailwind CSS on change"
	@echo "  make assets  Regenerate optimized AVIF/WebP images"
	@echo "  make brand   Regenerate favicons and the social sharing image"
	@echo "  make check   Format, test and build"

dev:
	$(GO) run ./cmd/server

build:
	$(GO) build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/server

run: build
	./$(BINARY)

test:
	$(GO) test ./... -count=1

fmt:
	gofmt -w ./cmd ./internal ./tests

css:
	npm run build:css

watch:
	npm run watch:css

assets:
	npm run optimize:images

brand:
	npm run brand:assets

check: fmt test build
