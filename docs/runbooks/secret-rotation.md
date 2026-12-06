# Runbook — Sır Rotasyonu

## Kapsam

| Sır | Konum | Rotasyon |
|---|---|---|
| `SESSION_SECRET` | SealedSecret | 90 gün |
| `CSRF_SECRET` | SealedSecret | 90 gün |
| `ANCHOR_SECRET_KEY` (ed25519) | SealedSecret | **yıllık** (mühürler eski anahtarla doğrulanır) |
| `DATABASE_URL` parolası | SealedSecret | 90 gün |
| Ödeme sağlayıcı anahtarları | SealedSecret | sağlayıcı politikası |

## SESSION_SECRET / CSRF_SECRET rotasyonu

```bash
# 1) yeni sır üret (32+ bayt)
NEW=$(openssl rand -base64 48 | tr -d '\n')

# 2) SealedSecret'ı güncelle
kubectl create secret generic bit-secrets \
  --from-literal=SESSION_SECRET="$NEW" \
  --dry-run=client -o yaml | kubeseal --format yaml > deploy/k8s/base/bit-secrets.sealed.yaml

git commit -am "chore(secrets): rotate session secret" && git push

# 3) ArgoCD senkron + rollout
argocd app sync bit-prod
kubectl -n bit-prod rollout restart deploy/bit-backend
kubectl -n bit-prod rollout status deploy/bit-backend
```

**Etki:** tüm oturumlar düşer (kullanıcılar yeniden giriş yapar). Bakım penceresinde yap.

## ANCHOR_SECRET_KEY rotasyonu (dikkat)

Delil mühürleri **eski** anahtarla imzalandı ve `public_key` kayıtla birlikte saklandı.
Doğrulama kayıtlı açık anahtarla yapıldığı için eski mühürler **geçerli kalır**.

```bash
# 1) yeni anahtar çifti
./bin/bit-anchor keygen

# 2) yeni secret_key'i SealedSecret'e yaz (public_key'i arşivle!)
# 3) yeni mühürlemeler yeni anahtarla; eskiler eski public_key ile doğrulanır
```

> **Kritik:** Eski `public_key` değerleri `evidence_items.public_key` kolonunda
> saklıdır — asla silme. Aksi hâlde eski deliller doğrulanamaz.

## Sızıntı şüphesi (acil)

```bash
# 1) TÜM sırları derhal döndür (yukarıdaki her satır)
# 2) git geçmişini tara
gitleaks detect --source . --redact -v
# 3) sızan sır git'e girdiyse: git filter-repo ile temizle + force-push + tüm klonlar
# 4) erişim loglarını incele (audit_log, traefik access log)
# 5) KVKK ihlal bildirimi değerlendir (72 saat) — docs/runbooks/kvkk-breach.md
```
