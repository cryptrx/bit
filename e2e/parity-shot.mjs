import { chromium } from 'playwright';
const browser = await chromium.launch();
for (const { w, h, theme, name } of [
  { w: 1600, h: 1000, theme: 'light', name: 'parity-final-1600-light' },
  { w: 1600, h: 1000, theme: 'dark', name: 'parity-final-1600-dark' },
  { w: 1280, h: 800, theme: 'light', name: 'parity-final-1280-light' },
  { w: 1280, h: 800, theme: 'dark', name: 'parity-final-1280-dark' },
]) {
  const page = await browser.newPage({ viewport: { width: w, height: h } });
  await page.goto('http://localhost:8080/login', { waitUntil: 'networkidle' });
  await page.fill('input[name="email"]', 'final@example.com');
  await page.fill('input[name="password"]', 'CorrectHorseBattery');
  await page.click('button[type="submit"]');
  await page.waitForURL(u => !u.pathname.includes('login'), { timeout: 15000 });
  await page.evaluate((t) => {
    document.documentElement.setAttribute('data-theme', t);
    try { localStorage.setItem('bit-theme', t); } catch (e) {}
  }, theme);
  await page.goto('http://localhost:8080/dashboard', { waitUntil: 'networkidle' });
  await page.waitForTimeout(700);
  await page.screenshot({ path: `/tmp/opencode/${name}.png` });
  await page.close();
}
await browser.close();
console.log('done');
