# Runbook — Dağıtım ve Geri Alma

## Ön koşullar

- `kubectl` erişimi (kubeconfig), `argocd` CLI
- `KUBECONFIG` doğru küneyi gösteriyor
- Sırlar SealedSecret ile tanımlı

## Staging'e dağıtım

```bash
# 1) imaj tag'i güncelle (GitOps)
cd deploy/k8s/overlays/staging
kustomize edit set image backend=ghcr.io/cryptrx/bit-backend:<SHA>
git commit -am "chore(deploy): staging <SHA>" && git push

# 2) ArgoCD senkronunu izle
argocd app get bit-staging --refresh
argocd app sync bit-staging

# 3) migration (PreSync Job otomatik; manuel doğrulama)
kubectl -n bit-staging logs job/bit-migrate

# 4) smoke
curl -sf https://staging.bit.example.com/healthz
curl -sf https://staging.bit.example.com/readyz
```

## Üretime dağıtım

```bash
# 1) sürüm etiketi (CD-prod workflow tetikler, manuel onay ister)
git tag -a v1.0.0 -m "v1.0.0" && git push origin v1.0.0

# 2) GitHub Actions → "CD — Production" → Review deployments → Approve

# 3) canary izleme (ilk 2 pod)
kubectl -n bit-prod rollout status deploy/bit-backend
kubectl -n bit-prod get pods -l app.kubernetes.io/name=bit-backend

# 4) smoke
curl -sf https://bit.example.com/healthz
curl -sf https://bit.example.com/metrics | grep bit_db_up
```

## Geri alma (rollback)

```bash
# 1) ArgoCD ile önceki revizyona dön
argocd app history bit-prod
argocd app rollback bit-prod <REVISION>

# 2) veya imaj tag'ini geri al
cd deploy/k8s/overlays/prod
kustomize edit set image backend=ghcr.io/cryptrx/bit-backend:<ÖNCEKI_SHA>
git commit -am "revert(deploy): prod <ÖNCEKI_SHA>" && git push
argocd app sync bit-prod

# 3) doğrula
kubectl -n bit-prod rollout status deploy/bit-backend
curl -sf https://bit.example.com/readyz
```

> **Uyarı:** Migration geri alınamaz (expand/contract kuralı). Şema değişikliği
> yapan sürümlerde önce uyumlu sürümü dağıt, sonra eskiyi kaldır.

## Migration kuralı (expand/contract)

1. **Expand:** yeni kolon/tablo ekle (nullable, varsayılanlı) — geriye uyumlu
2. **Deploy:** yeni kod hem eski hem yeni yolu destekler
3. **Migrate:** veriyi doldur (arka plan işi)
4. **Contract:** eski kolonu/yolu kaldır (ayrı sürüm)

Bu sıra olmadan rollback = veri kaybı.

## Sağlık kontrolleri

| Uç | Anlamı | Beklenen |
|---|---|---|
| `/healthz` | Süreç canlı | 200 "ok" |
| `/readyz` | DB erişilebilir | 200 "ready" |
| `/metrics` | Prometheus | `bit_db_up 1` |
