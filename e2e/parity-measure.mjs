import { chromium } from 'playwright';

const BASE = 'http://localhost:8080';
const USER = 'final@example.com';
const PASS = 'CorrectHorseBattery';

const combos = [
  { w: 1600, h: 1000, theme: 'light' },
  { w: 1600, h: 1000, theme: 'dark' },
  { w: 1280, h: 800, theme: 'light' },
  { w: 1280, h: 800, theme: 'dark' },
];

const browser = await chromium.launch();
const report = [];
for (const { w, h, theme } of combos) {
  const page = await browser.newPage({ viewport: { width: w, height: h } });
  await page.goto(`${BASE}/login`, { waitUntil: 'networkidle' });
  await page.fill('input[name="email"]', USER);
  await page.fill('input[name="password"]', PASS);
  await page.click('button[type="submit"]');
  await page.waitForURL(u => !u.pathname.includes('login'), { timeout: 15000 });
  await page.evaluate((t) => {
    document.documentElement.setAttribute('data-theme', t);
    try { localStorage.setItem('bit-theme', t); } catch (e) {}
  }, theme);
  await page.goto(`${BASE}/dashboard`, { waitUntil: 'networkidle' });
  await page.waitForTimeout(700); // entrance animations settle

  const m = await page.evaluate(() => {
    const de = document.documentElement;
    const q = (s) => {
      const el = document.querySelector(s);
      if (!el) return null;
      const r = el.getBoundingClientRect();
      return { w: Math.round(r.width), h: Math.round(r.height) };
    };
    const cv = de.clientWidth;
    const readingCards = [...document.querySelectorAll('.tlcard[data-kind="reading"]')];
    const vitalsCards = [...document.querySelectorAll('.vitals .vital')];
    return {
      url: location.pathname,
      theme: de.getAttribute('data-theme'),
      clientWidth: cv,
      scrollWidth: de.scrollWidth,
      overflowX: de.scrollWidth - cv,
      bodyOverflowX: document.body.scrollWidth - document.body.clientWidth,
      vitalsRow: q('.vitals'),
      vitalCount: vitalsCards.length,
      vitalCardDims: vitalsCards.slice(0, 2).map(el => {
        const r = el.getBoundingClientRect();
        return { w: Math.round(r.width), h: Math.round(r.height) };
      }),
      readingCardCount: readingCards.length,
      readingCardDims: readingCards.map(el => {
        const r = el.getBoundingClientRect();
        return { w: Math.round(r.width), h: Math.round(r.height) };
      }),
      tlmBody: q('.tlm__body'),
      tlm: q('.tlm'),
      tlmLeft: q('.tlm__left'),
      scrubber: q('.scrb, [class*="scrb"]'),
      overflowElements: [...document.querySelectorAll('body *')].filter(el => {
        const r = el.getBoundingClientRect();
        return r.right > cv + 1 || r.left < -1;
      }).slice(0, 8).map(el => `${el.tagName}.${(el.className||'').toString().slice(0,40)} right=${Math.round(el.getBoundingClientRect().right)}`),
    };
  });
  report.push({ viewport: `${w}x${h}`, ...m });
  await page.close();
}
await browser.close();
console.log(JSON.stringify(report, null, 2));
