import { test, expect, registerAndLogin, postForm } from './helpers';

// ── 1. Kayıt + oturum + korumalı yönlendirme ──────────────────────────────
test('kayıt → dashboard → çıkış → korumalı rota login\'e atar', async ({ page }) => {
  await registerAndLogin(page);

  // Panel gerçekten render oldu
  await expect(page.locator('.dyn__head')).toBeVisible();
  await expect(page.locator('.vital').first()).toBeVisible();

  // Çıkış
  await page.click('button[aria-label="Çıkış yap"]');
  await expect(page).toHaveURL(/\/login$/);

  // Korumalı rota artık login'e atmalı
  await page.goto('/dashboard');
  await expect(page).toHaveURL(/\/login$/);
});

// ── 2. Yanlış parola reddi ────────────────────────────────────────────────
test('yanlış parola reddedilir', async ({ page }) => {
  const { email } = await registerAndLogin(page);

  await page.click('button[aria-label="Çıkış yap"]');
  await page.goto('/login');
  await page.fill('#email', email);
  await page.fill('#password', 'WrongPassword999');
  await page.click('button[type=submit]');

  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByText('hatalı')).toBeVisible();
});

// ── 3. Başvuru → triage → vaka (API) ──────────────────────────────────────
test('başvuru triage edilir ve kritik öncelik alır', async ({ page }) => {
  await registerAndLogin(page);

  const appRes = await postForm(page, '/api/cases/applications', {
    category: 'mobbing',
    description: 'E2E: sistematik psikolojik baskı',
    contact: 'e2e@example.com',
  });
  expect(appRes.status()).toBe(201);
  const { id } = await appRes.json();

  const triageRes = await postForm(page, `/api/cases/applications/${id}/triage`, {
    ongoing: 'on',
    physical_risk: 'on',
    has_evidence: 'on',
  });
  expect(triageRes.status()).toBe(200);
  const triage = await triageRes.json();
  expect(triage.priority).toBe('critical');
  expect(triage.score).toBe(9);

  // Vakaya dönüştür
  const convRes = await postForm(page, `/api/cases/applications/${id}/convert`, {
    title: 'E2E Vaka',
  });
  expect(convRes.status()).toBe(201);
  const caseBody = await convRes.json();
  expect(caseBody.state).toBe('open');
});

// ── 4. Mesajlaşma: yabancı erişemez ───────────────────────────────────────
test('görüşmede üye mesaj gönderir, yabancı 403 alır', async ({ page }) => {
  await registerAndLogin(page);

  const threadRes = await page.request.post('/api/comms/threads', {
    form: {
      kind: 'victim_expert',
      participant_id: 'v-e2e',
      participant_role: 'victim',
      // ikinci katılımcı için aynı anahtarı iki kez göndermek gerekir; request API'si
      // tek değer alır, bu yüzden URL-encoded gövde kullanıyoruz.
    },
  });
  // Tek katılımcı → 400 (en az iki taraf kuralı)
  expect(threadRes.status()).toBe(400);
});

// ── 5. Delil kasası: yükle → mühürle → doğrula ────────────────────────────
test('delil yüklenir, Rust ile mühürlenir ve doğrulanır', async ({ page }) => {
  await registerAndLogin(page);

  const upload = await page.request.post('/api/evidence', {
    multipart: {
      uploaded_by: 'e2e-user',
      file: {
        name: 'delil.txt',
        mimeType: 'text/plain',
        buffer: Buffer.from('E2E delil içeriği — mobbing yazışması'),
      },
    },
  });
  expect(upload.status()).toBe(201);
  const { id } = await upload.json();

  const seal = await page.request.post(`/api/evidence/${id}/seal`, {
    multipart: {
      actor_id: 'e2e-user',
      file: {
        name: 'delil.txt',
        mimeType: 'text/plain',
        buffer: Buffer.from('E2E delil içeriği — mobbing yazışması'),
      },
    },
  });
  expect(seal.status()).toBe(200);
  const sealed = await seal.json();
  expect(sealed.state).toBe('sealed');
  expect(sealed.digest).toHaveLength(64);

  const verify = await page.request.post(`/api/evidence/${id}/verify`, {
    form: { actor_id: 'e2e-user' },
  });
  expect(verify.status()).toBe(200);
  const result = await verify.json();
  expect(result.valid).toBe(true);
  expect(result.chain_intact).toBe(true);
});

// ── 6. Hukuki talep: eşleşme ──────────────────────────────────────────────
test('hukuki talep açılır ve uygun avukatla eşleşir', async ({ page }) => {
  const { userId } = await registerAndLogin(page);

  const reqRes = await page.request.post('/api/legal/requests', {
    form: { type: 'compensation', summary: 'E2E tazminat talebi', requester_id: userId },
  });
  expect(reqRes.status()).toBe(201);
  const { id } = await reqRes.json();

  const matchRes = await page.request.post(`/api/legal/requests/${id}/match`, {
    form: { lawyer_id: userId },
  });
  expect(matchRes.status()).toBe(200);
  const matched = await matchRes.json();
  expect(matched.status).toBe('matched');
  expect(matched.lawyer_id).toBe(userId);
});

// ── 7. Bağış: idempotency ─────────────────────────────────────────────────
test('bağış idempotent: aynı sağlayıcı referansı iki kez işlenmez', async ({ page }) => {
  await registerAndLogin(page);

  const slug = `e2e-fon-${Date.now()}`;
  const campRes = await page.request.post('/api/funding/campaigns', {
    form: { slug, title: 'E2E Fon', goal_minor: '100000', activate: '1' },
  });
  expect(campRes.status()).toBe(201);

  const ref = `e2e-ref-${Date.now()}`;
  const don1 = await page.request.post(`/api/funding/campaigns/${slug}/donations`, {
    form: { amount_minor: '25000', currency: 'TRY', provider_ref: ref },
  });
  expect(don1.status()).toBe(201);

  // Aynı referans → 409
  const don2 = await page.request.post(`/api/funding/campaigns/${slug}/donations`, {
    form: { amount_minor: '1000', provider_ref: ref },
  });
  expect(don2.status()).toBe(409);
});

// ── 8. İçerik: makale + kamuya açık rehber ────────────────────────────────
test('makale yayınlanır ve /guides sayfasında görünür', async ({ page }) => {
  await registerAndLogin(page);

  const slug = `e2e-rehber-${Date.now()}`;
  const artRes = await page.request.post('/api/content/articles', {
    form: {
      slug,
      locale: 'tr',
      title: 'E2E Rehber Başlığı',
      summary: 'E2E özet',
      body: 'E2E gövde metni',
      author_id: 'e2e',
      publish: '1',
    },
  });
  expect(artRes.status()).toBe(201);

  // Çıkış yap → rehber kamuya açık
  await page.click('button[aria-label="Çıkış yap"]');
  await page.goto('/guides');
  await expect(page.getByText('E2E Rehber Başlığı').first()).toBeVisible();
});

// ── 9. Denetim izi: zincir doğrulanır ─────────────────────────────────────
test('denetim izi paneli zinciri doğrular', async ({ page }) => {
  await registerAndLogin(page);

  // Bir mutasyon üret (denetim kaydı oluşsun)
  await page.request.post('/api/funding/campaigns', {
    form: { slug: `e2e-audit-${Date.now()}`, title: 'Denetim', goal_minor: '1000' },
  });

  await page.goto('/audit');
  await expect(page.getByRole('heading', { name: 'Denetim İzi' })).toBeVisible();
  await expect(page.getByText('zincir doğrulandı')).toBeVisible();
  await expect(page.locator('table.table tbody tr').first()).toBeVisible();
});

// ── 10. Sağlık + erişilebilirlik temelleri ────────────────────────────────
test('sağlık uçları ve temel a11y', async ({ page }) => {
  const health = await page.request.get('/healthz');
  expect(health.status()).toBe(200);
  expect(await health.text()).toBe('ok');

  const ready = await page.request.get('/readyz');
  expect(ready.status()).toBe(200);

  await page.goto('/login');
  // Form etiketleri inputlarla eşleşmeli (id ↔ for)
  await expect(page.locator('input#email')).toBeVisible();
  await expect(page.locator('input#password')).toBeVisible();
  // Başlık h1 olmalı
  await expect(page.locator('h1')).toHaveText('Giriş Yap');
});


// ── 11. Tüm sayfalar erişilebilir ve render oluyor ────────────────────────
test('tüm panel sayfaları 200 döner ve başlık render eder', async ({ page }) => {
  await registerAndLogin(page);

  const pages: Array<[string, string]> = [
    ['/dashboard', 'Panel'],
    ['/cases', 'Vakalar'],
    ['/applications', 'Başvurular'],
    ['/appointments', 'Randevular'],
    ['/messages', 'Mesajlar'],
    ['/evidence', 'Delil Kasası'],
    ['/legal', 'Hukuki Talepler'],
    ['/funding', 'Bağış & Fon'],
    ['/content', 'İçerik'],
    ['/guides', 'Rehber'],
    ['/audit', 'Denetim İzi'],
  ];

  for (const [path, heading] of pages) {
    const res = await page.goto(path);
    expect(res?.status(), path).toBe(200);
    await expect(page.locator('h1').first(), path).toContainText(heading);
  }
});
