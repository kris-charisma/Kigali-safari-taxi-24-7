# syntax=docker/dockerfile:1
# Portable image for Railway, Koyeb, Fly.io, Cloud Run or any Docker host.

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app \
 && mkdir -p /app/data \
 && chown -R app:app /app
WORKDIR /app
COPY --from=build /out/server ./server
COPY --from=build /src/templates ./templates
COPY --from=build /src/static ./static
USER app
ENV APP_ENV=production
EXPOSE 8080
ENTRYPOINT ["./server"]
