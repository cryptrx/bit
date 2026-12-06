# Runbook — KVKK Veri İhlali (72 saat)

> Bu bir hukuki süreçtir. Aşağıdakiler teknik yönergedir; hukuki danışmanlık yerine geçmez.

## 0–1 saat: Tespit ve sınırlama

1. **Doğrula:** gerçek ihlal mi, yanlış alarm mı? (log, audit_log, alert)
2. **Sınırla:** etkilenen erişimi kes (token iptal, hesap dondurma, anahtar rotasyonu)
3. **Kanıtı koru:** logları değiştirme, snapshot al
   ```bash
   kubectl -n bit-prod logs deploy/bit-backend --since=24h > /tmp/incident-$(date +%s).log
   ```
4. **Olay kaydı aç:** zaman çizelgesi (UTC), etkilenen sistem, ilk gözlem

## 1–24 saat: Değerlendirme

| Soru | Kaynak |
|---|---|
| Hangi veri türleri? (kimlik, sağlık, hukuki?) | `evidence_items`, `legal_requests`, `messages` şeması |
| Kaç kişi etkilendi? | `SELECT count(DISTINCT ...)` sorgusu |
| Şifrelenmiş miydi? | DB at-rest, dosya SSE, delil zarf şifreleme |
| Yetkisiz erişim doğrulandı mı? | `audit_log`, traefik access log |

**Sınıflandırma:**
- **Yüksek risk:** sağlık verisi, hukuki süreç, kimlik + iletişim birlikte
- **Düşük risk:** yalnız e-posta (şifreli oturumda)

## 24–72 saat: Bildirim

1. **Kişisel Verileri Koruma Kurulu'na** bildirim (72 saat içinde)
   - Etkilenen veri kategorileri, kişi sayısı, olası sonuçlar, alınan önlemler
2. **Etkilenen kişilere** bildirim (yüksek risk ise, gecikmeksizin)
   - Anlaşılır dil, ne oldu, ne yapmalılar, iletişim kanalı
3. **İç kayıt:** ihlal defteri güncelle

## 72 saat sonrası: İyileştirme

1. Kök neden analizi (5-Why / balık kılçığı)
2. Teknik önlemler: eksik kontrolü ekle, test yaz (regresyon)
3. Runbook/süreç güncelle
4. Ekip retrospektifi (blameless)

## Önleyici kontroller (mevcut)

- `audit_log` append-only + hash zinciri
- `custody_entries` DB-level UPDATE/DELETE engeli
- PII loglarda maskeli; olay payload'larında gövde yok
- Erişim: RBAC + nesne düzeyi yetki; her uçta "başkasının verisi" testi
- `gitleaks` pre-commit + CI; `semgrep` SAST; `trivy` imaj taraması
