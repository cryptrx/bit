# bit — Mobbing Destek Platformu

Modüler monolit. **Go** platform + **Rust** (izole delil mühürleme) + **HTMX** (sunucu-render arayüz).
Yerelde çalışır; hazır olduğunda K3s'e taşınır.

```
                    ┌──────────────────────────────────────────┐
  Tarayıcı ────────▶│  Go platform (chi + templ + HTMX)        │
  (HTML/HTMX)       │  7 bağlam · 4 katman · tek binary        │
                    │  PostgreSQL · oturum · outbox · metrik   │
                    └────────────────┬─────────────────────────┘
                                     │ os/exec (dar sınır)
                    ┌────────────────▼─────────────────────────┐
                    │  Rust: bit-anchor                        │
                    │  blake3 + Ed25519 mühür/doğrula          │
                    └──────────────────────────────────────────┘
```

## Durum: F0–F5 tamamlandı

| Faz | Kapsam | Durum |
|---|---|---|
| **F0** | İskelet, CI/CD, mimari kontrat, Rust aracı | ✅ |
| **F1** | `identity` + `cases` (başvuru→triage→vaka→atama→randevu) + dashboard | ✅ |
| **F2** | `comms` (mesajlaşma) + `evidence` (delil kasası, Rust kripto) | ✅ |
| **F3** | `legal` (talep/avukat/süre) + `funding` (kampanya/bağış/iade) | ✅ |
| **F4** | `content` (makale/rehber) + kamuya açık `/guides` | ✅ |
| **F5** | Outbox dispatcher, metrikler, runbook'lar, K8s sertleştirme | ✅ |

## Hızlı başlangıç

```bash
# 1) bağımlılıklar (Postgres + Redis)
docker compose -f compose.dev.yml up -d db redis

# 2) Rust aracı
cargo build --release --manifest-path tools/bit-anchor/Cargo.toml
cp tools/bit-anchor/target/release/bit-anchor bin/

# 3) migration
go install github.com/pressly/goose/v3/cmd/goose@v3.30.2
goose -dir migrations postgres "postgres://bit:bit@localhost:55432/bit?sslmode=disable" up

# 4) anahtar + env
KEY=$(./bin/bit-anchor keygen | python3 -c "import sys,json;print(json.load(sys.stdin)['secret_key'])")
cp .env.example .env && echo "ANCHOR_SECRET_KEY=$KEY" >> .env

# 5) çalıştır
make run            # http://localhost:8080
```

## API (özet)

| Alan | Uçlar |
|---|---|
| Kimlik | `POST /register`, `POST /login`, `POST /logout` |
| Vaka | `POST /api/cases/applications`, `.../triage`, `.../convert`, `.../assign`, `.../appointments`, `.../state` |
| Mesaj | `POST /api/comms/threads`, `.../messages`, `.../close` |
| Delil | `POST /api/evidence` (multipart), `.../seal`, `.../verify` |
| Hukuk | `POST /api/legal/requests`, `.../match`, `.../close` |
| Fon | `POST /api/funding/campaigns`, `.../donations`, `.../refund` |
| İçerik | `POST /api/content/articles`, `.../publish` |
| Genel | `/`, `/guides`, `/dashboard`, `/metrics`, `/healthz`, `/readyz` |

## Mimari kurallar (CI'da zorunlu)

| Kural | Nerede denetlenir |
|---|---|
| `domain/` dış paket import etmez (yalnız `platform/events`) | `internal/arch/arch_test.go` |
| `application/` yalnız `domain/` + `events` import eder | aynı |
| Bağlamlar birbirini senkron import etmez (olay/port) | aynı |
| Kapsam eşiği ≥ %80 | `.github/workflows/ci.yml` |
| Sır yok | gitleaks (pre-commit + CI) |
| CVE yok (HIGH/CRITICAL) | trivy |
| Migration sapması yok | goose + CI |

## Repo düzeni

```
cmd/server/                 giriş noktası (composition root)
internal/config/            ortam yapılandırması
internal/db/                pgx havuzu
internal/contexts/
  identity/                 kimlik, rol, oturum
  cases/                    başvuru → triage → vaka → atama → randevu
  comms/                    görüşme, mesaj, katılımcı
  evidence/                 delil kasası, değişmez zincir, mühür
  legal/                    hukuki talep, avukat, süre
  funding/                  kampanya, bağış, iade
  content/                  makale, rehber, yayın
internal/arch/              mimari kontrat testleri
internal/platform/
  events/                   paylaşılan çekirdek (tip/arayüz)
  outbox/                   outbox yazıcı
  outboxdispatch/           dağıtıcı (SKIP LOCKED)
  metrics/                  Prometheus uç noktası
  session/ clientip/ dashboard/
web/views/                  templ şablonları (HTMX)
web/static/css/app.css      tasarım sistemi
migrations/                 goose SQL (6 migration)
deploy/docker/              imaj (distroless, non-root)
deploy/k8s/                 base + dev/staging/prod
tools/bit-anchor/           Rust delil aracı
docs/PLAN.md                tam plan
docs/runbooks/              deploy-rollback · secret-rotation · kvkk-breach
```

## Testler

```bash
make test              # birim (DB'siz)
make test-integration  # AYRI bit_test veritabanı ile (dev DB'yi ASLA kullanma)
make arch              # mimari kontrat
```

> **Uyarı:** Entegrasyon testleri tabloları TRUNCATE eder. `bit` (dev) veritabanına
> karşı ÇALIŞTIRMAYIN. `bit_test` kullanın:
> ```sql
> CREATE DATABASE bit_test OWNER bit;
> goose -dir migrations postgres "postgres://bit:bit@localhost:55432/bit_test?sslmode=disable" up
> ```

## Gözlemlenebilirlik

```bash
curl -s localhost:8080/metrics | grep ^bit_
# bit_requests_total, bit_responses_5xx, bit_outbox_lag, bit_db_up
```

## Gizlilik

Mağdur verisi işler. Sırlar `.env`/SealedSecret; asla commit edilmez. Testler sentetik veri.
Delil zinciri **append-only** (DB-level UPDATE/DELETE engeli). PII loglarda ve olay
payload'larında taşınmaz.
