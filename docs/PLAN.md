# BIT — MOBBING PLATFORMU / SIFIRDAN MİMARİ VE MÜHENDİSLİK PLANI

**Repo:** `cryptrx/bit` (boş, sıfırdan)
**Tarih:** 2026-12-06
**Hedef:** Çalışan, test edilmiş, K3s'te işleyen; 10 yıl bakılabilir mobbing destek platformu
**Ölçek varsayımı:** 1–3 geliştirici · tek ürün · KVKK/GDPR'ye tabi hassas veri
**Kaynak ders:** `mobbingtalos` denetimi (3.5/10) — 47 app, 7 çift yönlü bağımlılık, 88k LOC / 21 test

---

## 0. YÖNETİCİ ÖZETİ — 6 KARAR

| # | Karar | Seçim | Gerekçe (tek satır) |
|---|---|---|---|
| 1 | Dağıtım modeli | **Modüler monolit** (tek deployable) | 1–3 geliştirici için mikroservis = dağıtık monolit riski |
| 2 | Dil (çekirdek) | **Python 3.12 + Django 5.2 + Django Ninja** | Personel için hazır admin + olgun ORM/migration + AI ekosistemi |
| 3 | Dil (uydu) | **Şimdilik YOK**; Go/Rust *tetikleyiciye bağlı* | Zen: ölçülmüş ihtiyaç doğmadan servis eklenmez |
| 4 | Bağlam sayısı | **7 bounded context** (36 app değil) | Her context tek sahip, tek sorumluluk |
| 5 | Bağlayıcı mimari kontrat | **import-linter + katman kuralları, 1. commit'ten itibaren** | Denetimdeki 7 halkanın bir daha oluşmaması |
| 6 | Test/CI | **pytest %85 kapı + Playwright E2E + 9 aşamalı CI + GitOps CD** | "Test sonradan eklenir" yanılgısının tekrarını önlemek |

---

## 1. KAPSAM — ZEN İLE ÇİZİLMİŞ SINIR

### 1.1 Ürünün özü (MVP'ye giren 5 akış)

> *Başvuruyu al → doğru uzmana yönlendir → güvenli konuştur → hukuki süreci yürüt → delili koru.*

| Akış | Kullanıcı | Değer |
|---|---|---|
| **A1 Başvuru** | Mağdur | Anonim/üyeli başvuru, triage, uzman ataması |
| **A2 Güvenli iletişim** | Mağdur ↔ Uzman | Uçtan uca şifreli mesaj + dosya + randevu |
| **A3 Hukuki süreç** | Mağdur ↔ Avukat | Talep, belge, süre takibi, içtihat |
| **A4 Delil kasası** | Mağdur | Dosya yükleme, hash, zincir kaydı, dışa aktarma |
| **A5 Bağış** | Destekçi | Kampanya, ödeme, makbuz |

### 1.2 MVP DIŞI (bilinçli olarak yok — Faz 4+)

forum · sözlük · eğitim platformu (edX) · dergi (OJS) · iş ilanları · webinar · AI orkestrasyon
platformu · SPSS analitiği · NLP · çoklu SSO sağlayıcı · mobil uygulama

> **Kural:** Bunlar *ayrı ürünler*. Gerekirse **ayrı repo + ayrı dağıtım** olarak yaşar,
> çekirdeğin Django app'i olmaz. Denetimdeki 30 "SSO kabuk modeli" hatası buradan doğmuştu.

---

## 2. DİL VE TEKNOLOJİ — KARAR MATRİSİ

### 2.1 Değerlendirilen dört seçenek

| Kriter (ağırlık) | A: Django monolit | B: Go monolit | C: NestJS | D: Mikroservis (Py+Go+Rust) |
|---|---|---|---|---|
| Personel admin paneli hazır (×5) | **5/5** | 1/5 | 2/5 | 0/5 |
| 1–3 geliştirici hızı (×5) | **5/5** | 3/5 | 4/5 | 1/5 |
| CRUD/migration olgunluğu (×4) | **5/5** | 3/5 | 3/5 | 2/5 |
| Test altyapısı kolaylığı (×4) | 4/5 | **5/5** | 4/5 | 2/5 |
| K3s'te kaynak/kurulum (×3) | 3/5 | **5/5** | 2/5 | 2/5 |
| AI/PDF/e-posta ekosistemi (×3) | **5/5** | 2/5 | 3/5 | 3/5 |
| Operasyonel karmaşıklık (ters, ×4) | **4/5** | 4/5 | 4/5 | 1/5 |
| **Toplam** | **113/140** | 99/140 | 99/140 | 44/140 |

### 2.2 Karar: **A — Django modüler monolit**

**Neden (dürüst):** Ürünün %70'i vaka yönetimi ve belge iş akışıdır — bu iş **staff admin**
gerektirir. Django Admin'i Go'da yeniden yazmak 3–5 hafta ve sürekli bakım yükü demektir.
Denetimdeki felaket Django'nun değil, **sınırsızlığın** sonucuydu; bu plan sınırları
1. commit'te zorunlu kılar.

**Django'nun getirdiği ama disiplinle sınırlanan şeyler:**
| Nimet | Sınır (yoksa denetimdeki hata tekrar eder) |
|---|---|
| ORM | Domain katmanı ORM'i **import etmez**; repository portu arkasında |
| Admin | Yalnız *operasyon* içindir; iş kuralı admin'e yazılmaz |
| `django.contrib.*` | `platform/` altında; context'ler çekirdeğe sızmaz |
| Migration | Her PR'da zorunlu; `makemigrations --check` CI'da bloklayıcı |
| `settings.py` | **Tek** `config/settings/{base,dev,prod}.py` (denetimde 4 dosyaydı) |

### 2.3 Go ve Rust — ne zaman, hangi ölçümle

**Şimdi yazılmıyor.** Port arayüzleri bugünden hazır; taşıma *kontrollü* olur.

| Uydu servis | Dil | Tetikleyici (ölçülebilir) | Taşınacak | Süre |
|---|---|---|---|---|
| **Realtime gateway** (WS) | **Go** | Eşzamanlı WS > 500 **veya** p95 mesaj gecikmesi > 200 ms **veya** channels process RSS > 1 GB | `comms` WebSocket tüketicileri | 2 hafta |
| **Evidence anchoring CLI** | **Rust** | Günlük hash > 10.000 **veya** toplu doğrulama > 60 sn | `evidence/infra/anchoring` | 2 hafta |
| **Event dispatcher** | **Go** | Outbox gecikmesi > 30 sn veya Celery beat kırılganlığı | `platform/events` dispatcher | 1 hafta |
| **Medya işleme** (PDF/OCR/thumbnail) | **Go** | Yükleme p95 > 3 sn | `evidence`/`comms` medya | 2 hafta |

> **Neden bu eşikler:** Django Channels + Redis, *yüzlerce* eşzamanlı bağlantıyı rahat taşır.
> 500'ün altında Go'ya geçmek **ölçülmemiş optimizasyon**dur — Zen'e aykırı.
> Rust anchoring ise *batch* işidir, P95'i etkilemez; 10k/gün altında Python `hashlib`+`ed25519` yeter.

**Taşıma güvencesi:** Her uydu servis, çekirdekte bir **port** (`Protocol`) ile tanımlanır.
`EvidenceAnchorPort`, `RealtimePort`. Taşıma = port implementasyonunun değişmesi; domain'e dokunulmaz.

### 2.4 Nihai teknoloji yığını

```
Dil            Python 3.12 (Docker imajı; yerel 3.14 uyumsuz olabilir)
Web            Django 5.2 LTS · Django Ninja 1.x (typed, Pydantic v2, otomatik OpenAPI)
Async/WS       Django Channels 4 + Redis (Faz 1) → Go gateway (tetikleyici)
Görev          Celery 5 + Redis (beat + worker)
DB             PostgreSQL 16 (JSONB, full-text, row-level security)
Cache          Redis 7
Dosya          S3-uyumlu (MinIO on-cluster → Cloudflare R2/Hetzner) + SSE
Kimlik         django-allauth + TOTP (MFA) → OIDC (Faz 3)
Ödeme          iyzico (TR) · Stripe (opsiyonel)
E-posta/SMS    Anymail (Postmark/SES) · NetGSM (SMS)
Frontend       React 19 + TypeScript 5 (strict) + Vite 6
Veri           TanStack Query v5 (server state) · Zustand (UI state) · React Hook Form + Zod
UI             shadcn/ui (kopyalanan, sahip olunan kod) + Tailwind v4 + Radix
Test BE        pytest · pytest-django · factory_boy · hypothesis · freezegun
Test FE        vitest · Testing Library · MSW · Playwright · axe-core
Mimari         import-linter (kontrat) · ruff · mypy (django-stubs) · eslint · prettier
Güvenlik       gitleaks · semgrep · pip-audit · npm audit · trivy · cosign (keyless) · syft (SBOM)
K8s            Kustomize (base + overlays) · ArgoCD (GitOps) · Traefik · cert-manager · Sealed Secrets
Gözlem         OpenTelemetry → Tempo · Prometheus · Loki · Sentry · Grafana
```

**Neden Django Ninja, DRF değil:** Pydantic v2 şeması → OpenAPI'yi otomatik ve *doğru* üretir.
Denetimde `drf_spectacular` şema üretemiyordu (E001); bu tür sessiz kırılmalar istemiyoruz.
OpenAPI'den **TypeScript istemci tipleri** üretilir (`openapi-typescript`) → frontend/backend
sözleşmesi derleme anında doğrulanır.

---

## 3. MİMARİ ŞEMA

### 3.1 Katmanlar (her context'te aynı)

```
┌──────────────────────────────────────────────────────────────┐
│  adapters/http        Ninja router · DTO doğrulama · ≤30 satır│  ← dış dünya
├──────────────────────────────────────────────────────────────┤
│  adapters/persistence Django model · Repository impl · Query  │
├──────────────────────────────────────────────────────────────┤
│  adapters/integrations iyzico · NetGSM · S3 · LiveKit · mail  │
├──────────────────────────────────────────────────────────────┤
│  application          Use case · Port (Protocol) · UnitOfWork │
├──────────────────────────────────────────────────────────────┤
│  domain               Entity · Value Object · Policy · Event  │  ← SAF Python
└──────────────────────────────────────────────────────────────┘
                  Bağımlılık oku YALNIZ yukarıdan aşağı (içe)
```

**Zorunlu kurallar (CI'da zorlanır):**

| Kural | Kontrol |
|---|---|
| `domain/` hiçbir şeyi import etmez (django dâhil) | `import-linter` + `grep -r "import django" */domain/` |
| `application/` yalnız `domain/` + `ports` import eder | `import-linter` katman kontratı |
| Context'ler birbirini **senkron import etmez** | `import-linter` yasaklı modül listesi |
| Cross-context iletişim **yalnız olay** (outbox) | Review + kontrat |
| View ≤ 30 satır, içinde iş kuralı yok | Review + `radon` CC ≤ 10 |
| Domain/application kapsamı ≥ %90 | pytest-cov eşiği |

### 3.2 Yedi sınır (bounded context)

```
                    ┌─────────────────┐
                    │    identity     │  kullanıcı · rol · oturum · MFA
                    └────────┬────────┘
                             │ (olaylar)
   ┌──────────────┬──────────┼──────────┬──────────────┬─────────────┐
┌──▼───┐    ┌─────▼────┐ ┌───▼────┐ ┌───▼────┐   ┌─────▼────┐ ┌──────▼───┐
│cases │    │  comms   │ │ legal  │ │evidence│   │ funding  │ │ content  │
└──┬───┘    └─────┬────┘ └───┬────┘ └───┬────┘   └─────┬────┘ └──────┬───┘
   │              │          │          │              │             │
   └──────────────┴──────────┴────┬─────┴──────────────┴─────────────┘
                                  │
                        ┌─────────▼──────────┐
                        │ platform (kernel)  │ audit · events · flags
                        │  NOT a domain      │ observability · health
                        └────────────────────┘
```

| Context | Sorumluluk | Ana aggregate'ler |
|---|---|---|
| `identity` | kimlik, rol, oturum, MFA, KVKK rıza | `User`, `Role`, `Consent` |
| `cases` | başvuru → vaka → triage → atama → randevu → ölçme | `Application`, `Case`, `Assignment`, `Appointment`, `Assessment` |
| `comms` | mesaj, dosya, bildirim, e-posta/SMS, canlı oturum | `Thread`, `Message`, `Attachment`, `Notification` |
| `legal` | hukuki talep, avukat, belge, süre, içtihat | `LegalRequest`, `LawyerProfile`, `Deadline` |
| `evidence` | delil kasası, zincir, hash, mühür, dışa aktarma | `EvidenceItem`, `CustodyEntry`, `AnchorSeal` |
| `funding` | kampanya, bağış, ödeme, makbuz | `Campaign`, `Donation`, `Receipt` |
| `content` | rehber, blog, SSS, çeviri | `Article`, `Guide`, `Translation` |

### 3.3 Veri akışı — örnek: "Başvuru → atama → bildirim"

```
Mağdur  ──POST /api/cases/applications──▶  cases.adapters.http
                                              │ DTO (Pydantic)
                                              ▼
                                    cases.application.FileApplication (use case)
                                    ├─ Application.open(...)        [domain kuralı]
                                    ├─ repo.save(application)       [port → Postgres]
                                    └─ uow.publish(ApplicationFiled) [outbox]
                                              │
                     ┌────────────────────────┼────────────────────────┐
                     ▼                        ▼                        ▼
        platform/events dispatcher   comms.subscriber          identity.subscriber
        (Celery → Go'ya taşınabilir) "yeni başvuru bildirimi"   "triage kuyruğuna ekle"
```

**Halka yok:** `cases` kimseyi import etmez; herkes `ApplicationFiled` olayını dinler.
(Bu, denetimdeki `cases↔messaging`, `cases↔core` halkalarının çözümüdür.)

### 3.4 Outbox (halka kırma altyapısı — Faz 1'de kurulur)

```sql
CREATE TABLE platform_outbox (
  id            bigserial PRIMARY KEY,
  event_type    text        NOT NULL,   -- 'cases.ApplicationFiled'
  aggregate_id  uuid        NOT NULL,
  payload       jsonb       NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  published_at  timestamptz,            -- NULL = bekliyor
  attempts      int         NOT NULL DEFAULT 0
);
CREATE INDEX ON platform_outbox (published_at) WHERE published_at IS NULL;
```

- **Yazma:** use case ile **aynı transaction** → olay kaybolmaz
- **Yayın:** Celery beat (30 sn) → `SELECT ... FOR UPDATE SKIP LOCKED` → subscriber'lar
- **Gözetim:** `outbox_lag_seconds` metriği; > 30 sn alarm → Go dispatcher tetiği

---

## 4. VERİ TASARIMI — 5 KURAL

1. **Kimlik:** Her aggregate `UUIDv7` PK (sıralı, dağıtık güvenli, index dostu).
2. **Zaman:** `timestamptz` + `created_at`/`updated_at`; iş kuralı zamanları ayrı kolon.
3. **İndeks:** Sorgu yolu olan her FK ve filtre kolonu indeksli; `EXPLAIN` CI'da `slow query` kontrolü (Faz 3).
4. **PII:** `identity` ve `cases` içinde PII kolonları `pii_` ön ekiyle işaretlenir; şifreleme kapsamı otomatik türetilir.
5. **Silme:** KVKK için `soft_delete` + 30 gün sonra fiziksel silme işi (Celery); evidence kasası **immutable** (silinemez, yalnız mühürlenir).

---

## 5. TEST STRATEJİSİ — "HAT" (pipeline)

### 5.1 Piramit

```
        ╱  E2E (Playwright)  ╲        8–12 akış · 3 dk · PR'da etiketle
       ╱──────────────────────╲
      ╱  Entegrasyon (pytest)  ╲     gerçek Postgres/Redis · 2 dk
     ╱──────────────────────────╲
    ╱  Uygulama (use case)       ╲   fake repo (in-memory) · DB yok · 20 sn
   ╱──────────────────────────────╲
  ╱  Birim (domain)                ╲ saf Python · ms · en çok test
 ╱──────────────────────────────────╲
```

### 5.2 Araç ve kapsam kapıları

| Katman | Araç | Hedef kapsam | Süre |
|---|---|---|---|
| Domain (birim) | pytest + hypothesis (özellik testleri) | **≥ %95** | < 10 sn |
| Application (use case) | pytest + fake repo/fake UoW | **≥ %90** | < 30 sn |
| Adapters (entegrasyon) | pytest-django + Postgres servisi + `responses`/`respx` | ≥ %75 | < 2 dk |
| Sözleşme | OpenAPI snapshot + `openapi-typescript` drift kontrolü | %100 | < 10 sn |
| Frontend bileşen | vitest + RTL + MSW | ≥ %80 | < 60 sn |
| E2E | Playwright + docker-compose stack + axe | 10 kritik akış | < 4 dk |
| **Genel kapı** | — | **≥ %85**, düşerse CI kırmızı | — |

### 5.3 Zorunlu test kalıpları

- **Her use case için 1 happy + 2 hata senaryosu.** Yeni use case → test yoksa PR birleşmez.
- **Karakterizasyon testi:** eski sistemden taşınan her davranış için "aynı girdi → aynı çıktı" testi.
- **Özellik testi (hypothesis):** triage puanlama, süre hesaplama, para/kurallar gibi saf mantık.
- **Zaman testi:** `freezegun` — SLA/süre kuralları zamanla sınanır.
- **E2E 10 akış:** kayıt · giriş+MFA · başvuru · dosya yükle · mesajlaşma · randevu · hukuki talep · bağış · delil dışa aktarma · KVKK silme talebi.

### 5.4 Test verisi disiplini (KVKK)

- `factory_boy` üretir; **gerçek kişi verisi fixture'a girmez** (gitleaks + semgrep kuralı ile denetlenir).
- Test DB her koşuda geçici; kalıcı veri yok.
- **Yalnız sentetik** isim/TCKN/telefon (geçersiz checksum'lı TCKN üreteci).

---

## 6. CI/CD HATTI — 9 AŞAMA, TAM KURULUM

### 6.1 Akış diyagramı

```
 PR açıldı / push
        │
        ▼
┌───────────────────┐   ┌───────────────────┐   ┌────────────────────┐
│ 1 lint & type     │   │ 2 arch contracts  │   │ 3 security (fast)  │
│ ruff·mypy·eslint  │   │ import-linter     │   │ gitleaks·semgrep   │
│ prettier·tsc      │   │ radon CC ≤ 10     │   │ pip-audit·npm audit│
└─────────┬─────────┘   └─────────┬─────────┘   └──────────┬─────────┘
          └───────────┬───────────┴────────────────────────┘
                      ▼
        ┌──────────────────────────────┐
        │ 4 test-backend (matrix)      │  pytest · Postgres · Redis · coverage
        │ 5 test-frontend              │  vitest · coverage
        │ 6 contract (openapi drift)   │  schema üret → TS tipleri → diff
        └──────────────┬───────────────┘
                       ▼
        ┌──────────────────────────────┐
        │ 7 build & scan               │  buildx · trivy image · syft SBOM · cosign sign
        └──────────────┬───────────────┘
                       ▼  (yalnız main)
        ┌──────────────────────────────┐
        │ 8 e2e (Playwright)           │  compose stack + axe a11y
        └──────────────┬───────────────┘
                       ▼
        ┌──────────────────────────────┐
        │ 9 deploy → staging (GitOps)  │  kustomize tag bump → ArgoCD sync
        │   smoke: /healthz · login    │  başarısızsa otomatik rollback
        └──────────────────────────────┘
                       ▼  (yalnız tag v*)
                   prod (manuel onay + canary + smoke + rollback)
```

### 6.2 Dosya yapısı

```
.github/workflows/
├── ci.yml              # 1–7, her PR'da
├── e2e.yml             # 8, main + "e2e" etiketi
├── cd-staging.yml      # 9, main'e merge'te
├── cd-prod.yml         # tag v* + environment: production (manuel onay)
├── nightly.yml         # tam E2E · bağımlılık taraması · yedek doğrulama · k6 yük
└── release.yml         # changelog + GH release
```

### 6.3 Örnek: `ci.yml` (özet yapı)

```yaml
name: CI
on:
  pull_request:
  push:
    branches: [main]

concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true

permissions:
  contents: read
  packages: write
  id-token: write        # cosign keyless

jobs:
  lint-type:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-python@v5
        with: { python-version: '3.12', cache: pip }
      - run: pip install -r requirements/dev.txt
      - run: ruff check . && ruff format --check .
      - run: mypy backend                      # django-stubs, strict
      - uses: actions/setup-node@v4
        with: { node-version: 22, cache: npm, cache-dependency-path: frontend/package-lock.json }
      - run: npm ci --prefix frontend
      - run: npm run lint --prefix frontend && npm run typecheck --prefix frontend

  arch-contracts:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-python@v5
        with: { python-version: '3.12' }
      - run: pip install import-linter
      - run: lint-imports                     # .importlinter — BLOKLAYICI
      - run: |
          if grep -rE "^\s*(import|from)\s+django" backend/contexts/*/domain/; then
            echo "::error::domain katmanı django import edemez"; exit 1
          fi

  security-fast:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 }              # gitleaks tüm geçmiş
      - run: gitleaks detect --redact --verbose --exit-code 1
      - run: semgrep ci --config p/python --config p/security-audit

  test-backend:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16
        env: { POSTGRES_PASSWORD: test, POSTGRES_DB: bit_test }
        options: >-
          --health-cmd pg_isready --health-interval 5s --health-retries 10
        ports: ['5432:5432']
      redis:
        image: redis:7
        ports: ['6379:6379']
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-python@v5
        with: { python-version: '3.12', cache: pip }
      - run: pip install -r requirements/dev.txt
      - run: python manage.py makemigrations --check --dry-run
      - run: python manage.py check --deploy-fail-level ERROR
      - run: pytest -q --cov --cov-report=xml --cov-fail-under=85
      - uses: codecov/codecov-action@v4

  test-frontend:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with: { node-version: 22, cache: npm, cache-dependency-path: frontend/package-lock.json }
      - run: npm ci --prefix frontend
      - run: npm run test:coverage --prefix frontend    # vitest, eşik %80

  contract:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 }
      - run: pip install -r requirements/dev.txt && python manage.py spectacular --file /tmp/current.yaml
      - run: npx @redocly/cli diff /tmp/base.yaml /tmp/current.yaml   # kırıcı değişiklik = fail
      - run: npx openapi-typescript /tmp/current.yaml -o frontend/src/shared/api/schema.d.ts
      - run: git diff --exit-code frontend/src/shared/api/schema.d.ts  # tip drift = fail

  build-scan:
    needs: [lint-type, arch-contracts, test-backend, test-frontend, contract]
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: docker/setup-buildx-action@v3
      - uses: docker/login-action@v3
        with: { registry: ghcr.io, username: ${{ github.actor }}, password: ${{ secrets.GITHUB_TOKEN }} }
      - uses: docker/build-push-action@v6
        with:
          context: .
          file: deploy/docker/backend.Dockerfile
          push: ${{ github.event_name == 'push' }}
          tags: ghcr.io/cryptrx/bit-backend:${{ github.sha }}
      - run: trivy image --exit-code 1 --severity HIGH,CRITICAL ghcr.io/cryptrx/bit-backend:${{ github.sha }}
      - run: syft ghcr.io/cryptrx/bit-backend:${{ github.sha }} -o spdx-json > sbom.json
      - uses: sigstore/cosign-installer@v3
      - run: cosign sign --yes ghcr.io/cryptrx/bit-backend:${{ github.sha }}
```

### 6.4 GitOps dağıtım (K3s)

```
cd-staging.yml
  ├─ kustomize edit set image backend=ghcr.io/cryptrx/bit-backend:${SHA}
  ├─ git commit -m "chore(deploy): staging ${SHA}" && git push
  └─ ArgoCD (auto-sync + self-heal) → küme
       └─ PreSync: migration Job (expand/contract)
       └─ PostSync: smoke test Job (healthz + login + openapi)
cd-prod.yml
  ├─ environment: production  (manuel onaylayan)
  ├─ aynı tag bump → overlays/prod
  └─ ArgoCD sync + canary (2 pod) → smoke → tam yayılım
       └─ başarısız: `argocd app rollback bit-prod`
```

**Migration kuralı (kritik):** Geriye uyumlu **expand/contract**:
`1) kolon ekle (nullable) → 2) kod iki yolu destekle → 3) veriyi doldur → 4) eski yolu sil`.
Bu olmadan rollback = veri kaybı.

### 6.5 Branch ve sürüm politikası

| Dal | Amaç | Kural |
|---|---|---|
| `main` | dağıtılabilir | Korumalı; PR + tüm CI yeşil + 1 onay |
| `feat/*` | özellik | `main`'den; squash merge |
| `v*` tag | prod sürümü | SemVer; `release.yml` changelog üretir |
| — | commit | Conventional Commits zorunlu (commitlint CI'da) |

---

## 7. KUBERNETES / K3S TOPOLOJİSİ

### 7.1 Bileşenler

```
Ingress (Traefik, K3s dahili) + cert-manager (Let's Encrypt)
  │
  ├─ /                → frontend (nginx, statik SPA)         2–4 pod
  ├─ /api, /admin     → backend (uvicorn/gunicorn)           3–10 pod (HPA, CPU %70)
  ├─ /ws              → backend (channels)  → [Go gateway]   2–6 pod
  └─ /media           → S3/MinIO doğrudan (presigned URL)

İş yükleri:
  ├─ Job (PreSync)    → migrate
  ├─ Deployment worker → celery worker (CPU %70, KEDA/K8s HPA)
  ├─ Deployment beat   → celery beat (tek replica, Recreate stratejisi)
  └─ CronJob           → outbox dispatcher, KVKK silme, yedek doğrulama

Bağımlılıklar:
  ├─ PostgreSQL 16   →  yönetilen (tercih) veya CloudNativePG operatörü
  ├─ Redis 7         →  yönetilen veya cluster-mode
  └─ MinIO           →  veya R2/S3 (tercih: yönetilen)
```

### 7.2 Manifest yapısı (tek yol — denetimdeki 28 dosya karmaşası yok)

```
deploy/k8s/
├── base/
│   ├── kustomization.yaml
│   ├── backend-{deployment,service}.yaml
│   ├── frontend-{deployment,service}.yaml
│   ├── worker-{deployment}.yaml
│   ├── beat-{deployment}.yaml
│   ├── ingress.yaml
│   ├── hpa.yaml            backend 3→10 · worker 2→8
│   ├── pdb.yaml            minAvailable: 1 (backend, frontend)
│   ├── networkpolicy.yaml  default-deny + izinli akışlar
│   ├── serviceaccount.yaml  automountServiceAccountToken: false
│   └── configmap.yaml
└── overlays/
    ├── dev/      1 replica · DEBUG · SQL logger
    ├── staging/  2 replica · prod-benzeri
    └── prod/     3+ replica · HPA · PDB · kaynak limitleri sıkı
```

### 7.3 Sırlar

- **Sealed Secrets** (veya SOPS + age): şifreli sır git'te; anahtar kümede.
- ASLA düz `.env` commit edilmez. gitleaks pre-commit + CI.
- Rotasyon: DB/Redis/signing anahtarları 90 günde bir; prosedür `docs/runbooks/secret-rotation.md`.

### 7.4 Ortamlar

| Ortam | Amaç | Veri | Erişim |
|---|---|---|---|
| `dev` | geliştirme | sentetik | geliştirici |
| `staging` | kabul/E2E | **anonimleştirilmiş** kopya | ekip |
| `prod` | canlı | gerçek | yalnız on-call, MFA, audit |

**Kural:** prod verisi staging'e **ham taşınmaz**; anonimleştirme işi zorunlu (`docs/runbooks/anonimlestirme.md`).

---

## 8. GÖZLEMLENEBİLİRLİK VE OPERASYON

| Katman | Araç | Ne ölçer |
|---|---|---|
| Metrik | Prometheus + `django-prometheus` | RPS, p50/p95/p99, DB bağlantı, outbox lag, kuyruk derinliği |
| Log | Loki (JSON yapılandırılmış) | request_id, user_id (hash), context, olay |
| İz | OpenTelemetry → Tempo | use case → DB → dış servis zinciri |
| Hata | Sentry (BE + FE) | stack + release + breadcrumb |
| Uptime | Siyah-kutu (`/healthz`, `/readyz`) + synthetic | dışarıdan erişim + login |
| Panel | Grafana | 4 altın sinyal + iş KPI'ları |

**SLO'lar (Faz 5'te resmileşir):**
| SLO | Hedef |
|---|---|
| API kullanılabilirliği | %99.5 / ay |
| p95 okuma gecikmesi | < 300 ms |
| p95 yazma gecikmesi | < 600 ms |
| Outbox gecikmesi | < 30 sn |
| Hata bütçesi tükenince | özellik durur, güvenilirlik çalışması önceliklenir |

**Runbook'lar (Faz 0'da iskelet):** `deploy-rollback`, `db-restore`, `secret-rotation`,
`incident-response`, `kvkk-breach-72h`.

---

## 9. GÜVENLİK VE KVKK (tasarıma gömülü)

| Konu | Karar |
|---|---|
| Kimlik | allauth + TOTP zorunlu (personel), e-posta doğrulama, oturum 30 dk idle |
| Yetki | RBAC + nesne düzeyi (vaka sahibi/ataması); test: her uç için "başkasının verisi" senaryosu |
| Şifreleme | TLS 1.3 (HSTS preload) · DB at-rest · dosya SSE · **delil: zarf şifreleme** (vaka başına DEK, KMS anahtarıyla sarılı) |
| PII | `pii_` işaretli kolonlar; loglarda maskeleme; analitikte tuzlanmış hash |
| Denetim | Append-only `audit_log` (hash-zincirli) → `evidence` müdahalesiyle mühürlenebilir |
| KVKK | rıza kaydı, veri envanteri, silme talebi (30 gün SLA), ihlal bildirimi 72 saat runbook'u |
| Tedarik | her dış servis için DPA; yurt dışı aktarım kaydı |
| Uygulama | CSP (nonce), CSRF, CORS allowlist, rate limit, idempotency-key, boyut limiti |
| Tedarik zinciri | imaj imzalama (cosign), SBOM, `trivy` HIGH/CRITICAL kapı, dependency pin (`pip-compile`/`npm ci`) |

---

## 10. REPO YAPISI

```
bit/
├── backend/
│   ├── manage.py
│   ├── config/                     # settings/{base,dev,prod}.py · urls · asgi · wsgi
│   ├── contexts/
│   │   ├── identity/{domain,application,adapters,infra}
│   │   ├── cases/…  comms/…  legal/…  evidence/…  funding/…  content/…
│   ├── platform/                   # audit · events(outbox) · flags · observability · health
│   └── tests/                      # yalnız cross-context entegrasyon
├── frontend/
│   ├── src/
│   │   ├── app/                    # router · providers · layout
│   │   ├── shared/{api,ui,hooks,lib}   # TEK apiClient · schema.d.ts (üretilen)
│   │   └── features/<context>/     # identity · cases · comms · legal · evidence · funding · content
│   └── tests/e2e/                  # Playwright
├── deploy/
│   ├── docker/{backend,frontend}.Dockerfile
│   └── k8s/{base,overlays/{dev,staging,prod}}
├── docs/
│   ├── PLAN.md · ARCHITECTURE.md · ADR/ · runbooks/ · api/
├── requirements/{base,dev,prod}.{in,txt}    # pip-compile ile kilitli
├── .importlinter · pyproject.toml · .pre-commit-config.yaml
├── .github/workflows/{ci,e2e,cd-staging,cd-prod,nightly,release}.yml
├── Makefile
└── README.md                       # TEK kök doküman
```

**Anti-kaos kuralları:** kökte tek `.md`; `.env*` yok; `node_modules/`/`.venv/` yok;
`database-backups/` yok; `docker-compose` yalnız yerel geliştirme için (`compose.dev.yml`).

---

## 11. YOL HARİTASI (9 HAFTA)

| Faz | Hafta | Çıktı | Çıkış kriteri |
|---|---|---|---|
| **F0 Bootstrap** | 1 | İskelet + CI/CD + ilk test + K3s dev dağıtımı | `main`'e push → staging'e otomatik çıkar; 1 E2E yeşil; kapsam kapısı çalışıyor |
| **F1 identity + cases** | 2–4 | Kayıt/giriş/MFA; başvuru → triage → atama → randevu | `cases` domain %95 kapsam; 7 halka yok; admin çalışıyor |
| **F2 comms + evidence** | 5–7 | Mesajlaşma, dosya, bildirim; delil kasası + zincir | E2E: mesaj + dosya + delil dışa aktarma; p95 < 600 ms |
| **F3 legal + funding** | 8–9 | Hukuki talep/süre; kampanya/bağış/makbuz | iyzico test modu E2E; makbuz PDF; mutabakat raporu |
| **F4 content + parlaklık** | 10–11 | Rehber/blog/SSS/çeviri; admin UX | Lighthouse ≥ 90; a11y AA (axe 0 kritik) |
| **F5 sertleştirme** | 12 | Yük testi, DR tatbikatı, SLO, runbook'lar | k6 hedefi karşılandı; geri yükleme tatbikatı < 30 dk |

**Her fazın tanımı:** çalışan dağıtım + testli kod + güncel ADR + runbook.

---

## 12. RİSKLER VE ÖNLEMLER

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| Tek geliştirici darboğazı | **Yüksek** | Yüksek | Fazları küçük tut; F0–F2'yi bitir, sonra değerlendir |
| Django'ya "her şeyi koy" cazibesi | **Yüksek** | Yüksek | `import-linter` + `domain/` django yasağı + review |
| Test borcu yeniden birikmesi | Orta | Yüksek | Kapsam kapısı %85 CI'da bloklayıcı; yeni use case = test |
| K3s küme erişimi/CI sırları | Orta | Orta | kubeconfig'i GitHub secret; staging'e önce dene |
| KVKK ihlali (veri sızıntısı) | Düşük | **Çok yüksek** | Şifreleme, audit, least-privilege, gitleaks, DPA |
| Sözleşme kayması (FE/BE) | Orta | Orta | OpenAPI → TS tip üretimi CI'da drift kontrolü |
| Migration + rollback çakışması | Orta | Yüksek | expand/contract kuralı + PreSync Job |
| Aşırı mühendislik (Zen ihlali) | Orta | Orta | Go/Rust yalnız ölçülmüş tetikleyicide |

### 12.1 Dürüst not: repo görünürlüğü

`cryptrx/bit` şu an **public**. Mağdur verisi işleyen bir platformun kaynak kodu public
olabilir (sır yoksa), ama: (a) saldırı yüzeyi haritalanır, (b) ileride ticari sır olur,
(c) yanlışlıkla fixture/anahtar sızma riski artar. **Öneri: private yap.**

---

## 13. ONAYINIZI BEKLEYEN KARARLAR

| # | Karar | Önerim | Alternatif |
|---|---|---|---|
| 1 | Dil | Django modüler monolit + Ninja | Go monolit (admin'i elle yazmak kaydıyla) |
| 2 | 7 context listesi | §3.2'deki gibi | `content` MVP dışı bırakılabilir |
| 3 | Kimlik | allauth + TOTP → Faz 3'te OIDC | Authentik/Keycloak'ı 1. günden kur |
| 4 | Ödeme | iyzico (TR) | Stripe (uluslararası) |
| 5 | Dosya | Cloudflare R2 / Hetzner S3 | MinIO on-cluster (daha çok operasyon) |
| 6 | DB/Redis | Yönetilen (Neon/Hetzner) | CloudNativePG + Redis operatörü (K3s'te) |
| 7 | UI kiti | shadcn/ui (kod sahipliği) | frosted-ui (mevcut deneyim) |
| 8 | Veri | **Boş başlangıç** | Eski veriyi taşı (karakterizasyon testleri gerekir) |
| 9 | Repo | private yap | public kal |

---

## 14. F0'IN İLK 10 ADIMI (onay sonrası, 3 gün)

```bash
# 1) iskelet
django-admin startproject config backend && cd backend
python -m venv .venv && pip install -r ../requirements/dev.txt

# 2) yedi context iskeleti (domain/application/adapters/infra)
for c in identity cases comms legal evidence funding content; do
  mkdir -p contexts/$c/{domain,application,adapters,infra} && touch contexts/$c/__init__.py
done

# 3) mimari kontrat (kırmızıdan başlar, yeşil kalır)
cp ../.importlinter.template .importlinter && lint-imports

# 4) ilk dikey dilim: identity/RegisterUser
#    domain/email.py (VO) → application/register_user.py → adapters/http.py → test

# 5) pytest + kapsam kapısı
pytest --cov=contexts --cov-fail-under=85

# 6) CI: ci.yml (lint · arch · security · test-backend · test-frontend · contract · build-scan)

# 7) frontend: vite + ts strict + vitest + tek apiClient + openapi-typescript

# 8) Docker: deploy/docker/{backend,frontend}.Dockerfile (multi-stage, non-root, distroless/slim)

# 9) K3s: deploy/k8s/base + overlays/dev · ArgoCD Application · SealedSecret iskeleti

# 10) ilk push → CI yeşil → staging'e otomatik dağıtım → /healthz 200
```

---

## 15. TEK CÜMLELİK ÖZET

> **Django modüler monolit** (7 sınır, 4 katman, olay tabanlı), **Django Ninja + üretilen
> OpenAPI tipleri**, **pytest %85 kapı + Playwright**, **9 aşamalı CI + GitOps CD**,
> **K3s + ArgoCD + Traefik**, **KVKK'ya gömülü şifreleme ve denetim**; Go/Rust **yalnız
> ölçülmüş tetikleyicide** devreye girer. Zen: 7 context, tek dağıtım yolu, tek kök doküman.

---

**Karar:** Bu planı onaylıyorsan F0'a başlıyorum. Değişiklik istediğin madde varsa
(özellikle §13'teki 9 karar) söyle — planı güncelleyip sonra başlarım.
