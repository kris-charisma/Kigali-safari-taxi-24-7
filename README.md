# Kigali Safari Taxi 24/7

A premium, conversion-focused landing page for a private transportation company in Kigali, Rwanda. The site is server-rendered for speed and resilience, with a single-page marketing experience and a server-validated journey request flow.

**Services covered:** airport transfers, private taxi, city transport, safari road transfers, hotel transfers and custom journeys across Rwanda. The site is deliberately transportation-only — it does not sell tours, guiding, park permits, accommodation or tickets.

## Stack

| Layer | Choice |
| --- | --- |
| Server | Go 1.26, Chi v5 |
| Templates | `html/template`, server-rendered |
| Interactivity | HTMX 2.0 (vendored locally) |
| Styles | Tailwind CSS 4.3 |
| Fonts | DM Serif Display + Manrope, self-hosted WOFF2 |
| Images | AVIF + WebP with responsive `srcset`, local only |
| Tests | Go standard `testing`, full-router integration tests |

No CDN, third-party analytics, advertising pixels or remote fonts are used.

## Quick start

Requirements: Go 1.26+ and Node.js 20+ (Node is only needed to rebuild CSS or images).

```powershell
# 1. Install front-end build tools
npm ci

# 2. Compile the stylesheet (already committed, but safe to rebuild)
npm run build:css

# 3. Run the server
$env:APP_ENV = "development"
$env:PORT = "8080"
$env:SITE_URL = "http://localhost:8080"
go run ./cmd/server
```

Open <http://localhost:8080>.

For a production-style local binary:

```powershell
go build -trimpath -ldflags="-s -w" -o server.exe ./cmd/server
$env:APP_ENV = "production"
$env:PORT = "8080"
$env:SITE_URL = "https://your-domain.example"
$env:CSRF_SECRET = "at-least-32-random-characters"
.\server.exe
```

> `CSRF_SECRET` is mandatory in production. In development a random ephemeral key is generated, which means form sessions reset when the server restarts.

## Configuration

All configuration is read from environment variables. See [`.env.example`](.env.example) for the full annotated list. The server does not load `.env` files automatically; export the variables in your shell, process manager or hosting platform.

Key settings:

| Variable | Default | Notes |
| --- | --- | --- |
| `APP_ENV` | `development` | Use `production` to enable secure defaults |
| `PORT` | `8080` | HTTP listen port |
| `SITE_URL` | `http://localhost:8080` | Canonical origin; must be HTTPS in production |
| `CSRF_SECRET` | generated in dev | Required in production; 32+ characters |
| `COOKIE_SECURE` | true in production | Enables the `Secure` cookie flag and HSTS |
| `TRUST_PROXY` | `false` | Only enable behind a trusted reverse proxy |
| `BOOKINGS_FILE` | `data/bookings.jsonl` | Append-only request store |
| `BOOKING_RATE_COUNT` | `10` | Requests allowed per IP per window |
| `BOOKING_RATE_WINDOW` | `15m` | Rate-limit window |
| `PHONE_DISPLAY` | `+250 788 474 424` | Visible phone number |
| `PHONE_E164` | `+250788474424` | `tel:` link number |
| `WHATSAPP_NUMBER` | `250788474424` | WhatsApp number without `+` |
| `CONTACT_EMAIL` | `kigalisafari.taxi@gmail.com` | Contact email |

`GOOGLE_REVIEWS_URL` is optional and stays empty until a genuine review profile exists.

## Booking request flow

The form is intentionally framed as a **request**, never an automatic confirmation.

1. `GET /` issues a signed, single-use CSRF token bound to an HttpOnly, SameSite=Lax cookie.
2. `POST /booking` enforces:
   - a 64 KB body limit;
   - per-IP token-bucket rate limiting (`429` + `Retry-After`);
   - same-origin checks (`403`);
   - signed CSRF verification (`403`) and single-use replay protection (`409`);
   - server-side validation (`422`), including dates, time, passenger count, phone, email, consent and a honeypot field.
3. A valid request receives a reference such as `KST-20261207-ABCDE` and is appended to `BOOKINGS_FILE` as one JSON object per line with status `pending_confirmation`.
4. HTMX receives an inline success partial; non-JavaScript clients receive a `303` redirect to the receipt state.
5. Any persistence failure releases the CSRF reservation so a genuine retry can succeed.

Form values and field-level errors are preserved when validation fails.

### Operating the request inbox

The application stores requests; it does not send email or SMS by itself. For production, connect the JSONL file to your booking desk in one of these ways:

- monitor `data/bookings.jsonl` with your existing operations tooling;
- tail the file into email/chat automation;
- replace `internal/services.BookingStore` with a database or CRM adapter while keeping the same `Save` contract.

Each line contains the booking reference, status, timestamps, route, passenger count, service type, contact details and optional notes. Treat the file as personal data: it is excluded from version control and written with owner-only permissions on Unix-like systems.

Rotate or archive the file as part of normal operations. The in-memory rate limiter is suitable for a single application instance; use a shared store if you run multiple replicas.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/` | Landing page and booking form |
| `POST` | `/booking` | Validate, persist and acknowledge a request |
| `GET` | `/sitemap.xml` | XML sitemap |
| `GET` | `/robots.txt` | Crawler policy |
| `GET` | `/healthz`, `/readyz` | JSON health probes |
| `GET` | `/favicon.ico`, `/favicon.svg`, `/apple-touch-icon.png` | Icons |
| `GET` | `/static/*` | Fonts, images, CSS, JS and vendored HTMX |

Unknown routes render a branded `404`. Panics are recovered, logged and returned as a styled `500`.

## Security and privacy

- Strict CSP with a per-request nonce for structured data; no third-party scripts.
- `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy`, `Permissions-Policy`, COOP/CORP and optional HSTS.
- HMAC-signed, cookie-bound, single-use CSRF tokens.
- Body size limits, honeypot, origin checks and per-IP rate limiting.
- Structured request logs exclude form contents; form PII is never logged.
- Booking data is append-only JSONL outside the web root and absent from git.
- One essential cookie (`kst_csrf`); no analytics or advertising cookies.
- The site does not claim reviews, ratings, review counts or automatically confirmed bookings. The testimonial section is an honest placeholder until real, permissioned feedback is available.

## Development commands

```bash
make dev      # run the server
make test     # go test ./... -count=1
make fmt      # gofmt
make build    # production binary
make css      # compile Tailwind
make watch    # Tailwind watch mode
make assets   # regenerate optimized images from assets/source
make brand    # regenerate emblem, logo, favicons and og-cover.jpg
make check    # fmt + test + build
```

Equivalent npm scripts: `build:css`, `watch:css`, `optimize:images`, `brand:assets`.

Template changes are picked up automatically in development (`APP_ENV=development`); production parses templates once at startup.

## Brand assets

The official artwork lives at `assets/source/Kigali Safari Taxi Logo.png`. `npm run brand:assets` crops the circular emblem, regenerates the favicon set and Apple touch icon, rebuilds the social-share JPEG and refreshes the horizontal print logo. The header and footer pair the cleaned emblem with a typeset wordmark so the brand stays legible at compact sizes.

## Tests

```bash
go test ./... -count=1
```

Coverage includes:

- booking validation boundaries and normalization;
- CSRF signing, cookie binding, tamper rejection and single-use behavior;
- JSONL persistence, references and file permissions;
- full-router integration tests for every public page, SEO endpoints, static assets, security headers, 404s;
- HTMX success, replay rejection (`409`), validation errors (`422`), cross-origin rejection (`403`), honeypot and rate limiting (`429`);
- non-JavaScript redirect and receipt flow.

Windows skips the Unix permission-bit assertion; the secure file mode still applies on Unix-like deployments.

## Production checklist

1. Set `APP_ENV=production`, an HTTPS `SITE_URL`, `COOKIE_SECURE=true` (default) and a strong `CSRF_SECRET`.
2. Put the app behind a TLS-terminating reverse proxy. Enable `TRUST_PROXY` only if that proxy is trusted and sets forwarding headers.
3. Ensure `data/` is writable by the service user and persisted across deploys; back it up as personal data.
4. Wire `data/bookings.jsonl` into your booking desk (see above) and define a response-time commitment.
5. Run `go test ./...`, `npm ci`, `npm run build:css`, then build with `-trimpath`.
6. Confirm `/healthz`, `/sitemap.xml`, `/robots.txt`, CSP headers and a real booking submission.
7. Replace the testimonial placeholder only with genuine, permissioned guest feedback. Never invent ratings or review counts.
8. Recheck phone, WhatsApp and email before launch.

## Project layout

```text
cmd/server/            entry point, graceful shutdown, structured logging
internal/config/       environment configuration
internal/handlers/     routes, booking flow, SEO, error pages
internal/middleware/   request IDs, logging, recovery, security headers, client IP
internal/services/     CSRF, rate limiting, JSONL booking store
internal/validation/   server-side booking validation
internal/web/          template renderer and page data
templates/             layouts, partials and pages
src/app.css            Tailwind theme and design system
static/                compiled CSS, JavaScript, fonts, images, favicons
scripts/               image optimization and brand asset generation
tests/                 full-router integration tests
data/                  generated booking requests (git-ignored)
```

## Photography

All photography is local and optimized. Images were cropped, resized and converted to AVIF and WebP for performance.

## Contact

- Phone / WhatsApp: **+250 788 474 424**
- Email: **kigalisafari.taxi@gmail.com**
- Kigali, Rwanda — available 24 hours a day, 7 days a week
