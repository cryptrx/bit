# syntax=docker/dockerfile:1.7
# --- Build aşaması ---
FROM golang:1.27-alpine AS build

WORKDIR /src

# Bağımlılıkları önce kopyala (katman önbelleği)
COPY go.mod go.sum ./
RUN go mod download

# templ CLI (şablon üretimi)
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1100

COPY . .

# Üret + derle (statik, CGO'suz)
RUN templ generate && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bit ./cmd/server

# --- Çalışma aşaması (distroless, non-root) ---
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/bit /app/bit

# distroless nonroot: UID 65532
USER nonroot:nonroot
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/app/bit", "--healthcheck-probe"]

ENTRYPOINT ["/app/bit"]
