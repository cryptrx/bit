.PHONY: help generate build run test test-integration cover lint arch tidy fmt vet rust-test e2e docker ci

help:  ## Komutları listele
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

generate:  ## templ şablonlarını üret
	templ generate

build: generate  ## binary derle
	go build -o bin/bit ./cmd/server

run: generate  ## yerel çalıştır (compose bağımlılıkları açık olmalı)
	go run ./cmd/server

test: generate  ## birim testleri (DB'siz)
	go test ./... -count=1

test-integration: generate  ## entegrasyon testleri (AYRI bit_test DB gerekir)
	BIT_TEST_DATABASE_URL=$${BIT_TEST_DATABASE_URL:-postgres://bit:bit@localhost:55432/bit_test?sslmode=disable} \
		go test -tags=integration ./... -count=1

cover: generate  ## kapsam raporu + eşik kontrolü
	go test ./... -covermode=atomic -coverprofile=coverage.out -count=1
	go tool cover -func=coverage.out | tail -1

lint:  ## golangci-lint
	golangci-lint run ./...

arch:  ## mimari kontrat testleri
	go test ./internal/arch/... -v

fmt:  ## gofmt
	gofmt -w ./cmd ./internal ./web

vet:  ## go vet
	go vet ./...

rs-test:  ## Rust bit-anchor testleri
	cd tools/bit-anchor && cargo test

e2e:  ## Playwright E2E (opsiyonel, frontend hazır olunca)
	@echo "E2E henüz iskelet — Faz 2'de etkinleşir"

docker:  ## imaj derle
	docker build -f deploy/docker/backend.Dockerfile -t ghcr.io/cryptrx/bit-backend:dev .

ci: generate fmt vet lint arch test  ## CI'ın yerel karşılığı
