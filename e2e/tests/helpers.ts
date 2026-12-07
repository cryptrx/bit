import { test, expect, type Page } from '@playwright/test';

// Her testte benzersiz e-posta (paralel/tekrarlı koşularda çakışmasın).
function uniqueEmail(): string {
  return `e2e-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
}

const PASSWORD = 'CorrectHorseBattery';

/** Yeni kullanıcı kaydedip oturum açar. Oturum çerezinden kullanıcı ID'si alınamadığı
 *  için boş döner; testler gerektiğinde /settings'ten okuyabilir. */
export async function registerAndLogin(page: Page): Promise<{ email: string; userId: string }> {
  const email = uniqueEmail();
  await page.goto('/register');
  await page.fill('#email', email);
  await page.fill('#password', PASSWORD);
  await page.fill('#display_name', 'E2E Kullanıcı');
  await page.click('button[type=submit]');
  await expect(page).toHaveURL(/\/dashboard$/);
  const userId = await page.evaluate(async () => {
    const html = await (await fetch('/settings')).text();
    const m = html.match(/value="([0-9a-f-]{36})"/);
    return m ? m[1] : '';
  });
  return { email, userId };
}

/** Form gönderir ve yanıtı döner. */
export async function postForm(page: Page, path: string, fields: Record<string, string>) {
  return page.request.post(path, { form: fields });
}

export { test, expect, PASSWORD, uniqueEmail };
