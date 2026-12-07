import { test, expect } from './helpers';
import { registerAndLogin } from './helpers';

// ── UI etkileşimleri: formlar, HTMX tazeleme, toast ────────────────────────

test('başvuru formu kaydeder ve liste tazelenir', async ({ page }) => {
  await registerAndLogin(page);
  await page.goto('/applications');

  const form = page.locator('form[data-success="Başvuru kaydedildi"]');
  const unique = 'UI testi ' + Date.now().toString(36) + ': sistematik dışlama';
  await form.locator('select[name="category"]').selectOption('mobbing');
  await form.locator('textarea[name="description"]').fill(unique);
  await form.locator('input[name="contact"]').fill('ui-test@example.com');
  const before = await page.locator('.appcard').count();
  await form.locator('button[type=submit]').click();

  await expect(page.locator('.toast').first()).toBeVisible({ timeout: 8000 });
  await expect(page.locator('.appcard').filter({ hasText: unique })).toHaveCount(1, { timeout: 8000 });
  expect(await page.locator('.appcard').count()).toBe(before + 1);
});

test('ayarlar: görünen ad değişir', async ({ page }) => {
  await registerAndLogin(page);
  await page.goto('/settings');

  const newName = 'UI Ad ' + Date.now().toString(36);
  await page.fill('input[name="display_name"]', newName);
  await page.click('form[data-success="Profil güncellendi"] button[type=submit]');

  await expect(page.locator('.toast').first()).toBeVisible({ timeout: 8000 });
  await page.waitForTimeout(700);
  await page.reload();
  await expect(page.locator('input[name="display_name"]')).toHaveValue(newName);
});

test('ayarlar: yanlış parola hatası toast olarak görünür', async ({ page }) => {
  await registerAndLogin(page);
  await page.goto('/settings');

  await page.fill('input[name="current_password"]', 'yanlis-parola-123');
  await page.fill('input[name="new_password"]', 'YeniParolaCokGuclu123');
  await page.click('form[data-success="Parola güncellendi"] button[type=submit]');

  await expect(page.locator('.toast').first()).toBeVisible({ timeout: 8000 });
  await expect(page.locator('.toast').first()).toContainText(/parola/i);
});

test('randevu formu geçmiş tarih için hata toast gösterir', async ({ page }) => {
  const { userId } = await registerAndLogin(page);

  // kendi vakasını yarat: başvuru → triyaj → dönüştür
  const appRes = await page.request.post('/api/cases/applications', {
    form: {
      applicant_id: userId, category: 'mobbing',
      description: 'Randevu testi için vaka', contact: 'randevu@example.com',
    },
  });
  expect(appRes.status()).toBe(201);
  const { id: appID } = await appRes.json();
  await page.request.post(`/api/cases/applications/${appID}/triage`, { form: { ongoing: 'on' } });
  const convRes = await page.request.post(`/api/cases/applications/${appID}/convert`, {
    form: { title: 'Randevu Testi Vakası ' + Date.now() },
  });
  expect(convRes.status()).toBe(201);

  await page.goto('/appointments');
  const form = page.locator('form[data-success="Randevu planlandı"]');
  const caseSel = form.locator('select[name="case_id"]');
  expect(await caseSel.locator('option').count()).toBeGreaterThan(1);
  await caseSel.selectOption({ index: 1 });
  await form.locator('select[name="expert_id"]').selectOption({ index: 1 });

  await form.locator('input[type="datetime-local"]').fill('2020-01-01T10:00');
  await form.locator('input[name="duration_min"]').fill('45');
  await form.locator('button[type=submit]').click();

  // sunucu geçmiş tarihi reddeder → hata toast
  await expect(page.locator('.toast').first()).toBeVisible({ timeout: 10000 });
  await expect(page.locator('.toast').first()).toContainText(/geçmiş/i);
});
