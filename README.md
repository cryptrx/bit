# bit — Mobbing Destek Platformu

Modüler monolit. **Go** platform + **Rust** (izole delil mühürleme aracı) + **HTMX** (sunucu-render arayüz).
Yerelde çalışır; hazır olduğunda K3s'e taşınır.

```
                    ┌──────────────────────────────────────────┐
   Tarayıcı ──────▶ │  Go platform (chi + templ + HTMX)        │
   (HTML/HTMX)      │  7 bağlam · 4 katman · tek binary        │
                    │  PostgreSQL · session · outbox           │
                    └────────────────┬─────────────────────────┘
                                     │ os/exec (dar sınır)
                    ┌────────────────▼─────────────────────────┐
                    │  Rust: bit-anchor                        │
                    │  blake3 + Ed25519 mühür/doğrula          │
                    └──────────────────────────────────────────┘
```

## Hızlı başlangıç

```bash
# 1) bağımlılıklar (Postgres + Redis)
docker compose -f compose.dev.yml up -d db redis

# 2) migration
go install github.com/pressly/goose/v3/cmd/goose@v3.30.2
goose -dir migrations postgres "postgres://bit:bit@localhost:5432/bit?sslmode=disable" up

# 3) çalıştır
cp .env.example .env
make run            # http://localhost:8080

# 4) testler
make test           # birim (DB'siz)
make test-integration  # AYRI bit_test veritabanı ile (dev DB'yi ASLA kullanma)
make arch           # mimari kontrat
```

> **Uyarı:** Entegrasyon testleri tabloları TRUNCATE eder. `bit` (dev) veritabanına
> karşı ÇALIŞTIRMAYIN. `bit_test` kullanın:
> ```sql
> CREATE DATABASE bit_test OWNER bit;
> goose -dir migrations postgres "postgres://bit:bit@localhost:55432/bit_test?sslmode=disable" up
> ```

## Mimari kurallar (CI'da zorunlu)

| Kural | Nerede denetlenir |
|---|---|
| `domain/` dış paket import etmez | `internal/arch/arch_test.go` |
| `application/` yalnız `domain/` import eder | aynı |
| Bağlamlar birbirini senkron import etmez (olay/port) | aynı |
| Kapsam eşiği ≥ %80 | `ci.yml` |
| Sır yok | gitleaks (pre-commit + CI) |
| CVE yok (HIGH/CRITICAL) | trivy |
| Migration sapması yok | `ci.yml` (goose) |

## Repo düzeni

```
cmd/server/                 giriş noktası (composition root)
internal/config/            ortam yapılandırması
internal/db/                pgx havuzu
internal/contexts/identity/ referans dikey dilim (domain→application→adapters)
internal/arch/              mimari kontrat testleri
internal/platform/session/  imzalı oturum çerezi
web/views/                  templ şablonları (HTMX)
migrations/                 goose SQL
deploy/docker/              imaj
deploy/k8s/                 base + overlays (dev/staging/prod)
tools/bit-anchor/           Rust delil aracı
.github/workflows/          ci · cd-staging · cd-prod · nightly · release
docs/PLAN.md                tam plan (dil/mimari/CI/CD gerekçeli)
```

## Durum

- [x] F0: iskelet, CI/CD, mimari kontrat, ilk dikey dilim (identity), Rust aracı
- [ ] F1: cases (başvuru → triage → atama → randevu)
- [ ] F2: comms + evidence
- [ ] F3: legal + funding
- [ ] F4: content + a11y/performans
- [ ] F5: sertleştirme + K3s prod

## Gizlilik

Mağdur verisi işler. Sırlar `.env`/SealedSecret; asla commit edilmez. Testler sentetik veri.
