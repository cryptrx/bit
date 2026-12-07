/* bit — etkileşim katmanı (komut paleti, toast, tema geçişi, kısayollar) */
(function () {
  'use strict';

  // ── Tema + View Transitions ────────────────────────────────────────────
  window.bitToggleTheme = function () {
    const el = document.documentElement;
    const next = el.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
    const apply = () => {
      el.setAttribute('data-theme', next);
      try { localStorage.setItem('bit-theme', next); } catch (e) {}
    };
    if (document.startViewTransition && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      document.startViewTransition(apply);
    } else {
      apply();
    }
    bitToast(next === 'dark' ? 'Karanlık mod' : 'Aydınlık mod', 'ok', 1400);
  };

  // ── Toast ──────────────────────────────────────────────────────────────
  function ensureToasts() {
    let c = document.querySelector('.toasts');
    if (!c) {
      c = document.createElement('div');
      c.className = 'toasts';
      c.setAttribute('role', 'status');
      c.setAttribute('aria-live', 'polite');
      document.body.appendChild(c);
    }
    return c;
  }

  window.bitToast = function (message, kind, ms) {
    const c = ensureToasts();
    const t = document.createElement('div');
    t.className = 'toast' + (kind ? ' toast--' + kind : '');
    t.textContent = message;
    c.appendChild(t);
    setTimeout(() => {
      t.style.transition = 'opacity .25s, transform .25s';
      t.style.opacity = '0';
      t.style.transform = 'translateY(8px)';
      setTimeout(() => t.remove(), 260);
    }, ms || 2200);
  };

  // ── Komut paleti ───────────────────────────────────────────────────────
  const COMMANDS = [
    { label: 'Panel', hint: 'G', href: '/dashboard' },
    { label: 'Yeni başvuru triyajı', hint: 'Başvurular', href: '/applications' },
    { label: 'Vakalar', hint: 'V', href: '/cases' },
    { label: 'Randevular', hint: 'R', href: '/appointments' },
    { label: 'Rehber', hint: 'R', href: '/guides' },
    { label: 'Denetim izi', hint: 'D', href: '/audit' },
    { label: 'Tema değiştir', hint: 'T', action: () => window.bitToggleTheme() },
    { label: 'Çıkış yap', hint: 'Q', action: () => {
        const f = document.createElement('form');
        f.method = 'POST'; f.action = '/logout';
        document.body.appendChild(f); f.submit();
      } },
  ];

  let cmdOpen = false;
  let cmdActive = 0;
  let cmdFiltered = COMMANDS.slice();

  function buildCmdk() {
    if (document.querySelector('.cmdk')) return;
    const root = document.createElement('div');
    root.className = 'cmdk';
    root.innerHTML = `
      <div class="cmdk__overlay" data-close></div>
      <div class="cmdk__panel" role="dialog" aria-modal="true" aria-label="Komut paleti">
        <input class="cmdk__input" type="text" placeholder="Komut ara… (Esc kapat)" aria-label="Komut ara" />
        <div class="cmdk__list" role="listbox"></div>
      </div>`;
    document.body.appendChild(root);
    root.querySelector('[data-close]').addEventListener('click', closeCmdk);
    root.querySelector('.cmdk__input').addEventListener('input', (e) => {
      const q = e.target.value.toLowerCase();
      cmdFiltered = COMMANDS.filter((c) => c.label.toLowerCase().includes(q));
      cmdActive = 0;
      renderCmdItems();
    });
    root.addEventListener('keydown', onCmdKey);
  }

  function renderCmdItems() {
    const list = document.querySelector('.cmdk__list');
    if (!list) return;
    if (cmdFiltered.length === 0) {
      list.innerHTML = '<div class="cmdk__empty">Sonuç yok</div>';
      return;
    }
    list.innerHTML = cmdFiltered.map((c, i) =>
      `<div class="cmdk__item" role="option" data-idx="${i}" data-active="${i === cmdActive}">
         <span>${c.label}</span><small>${c.hint || ''}</small>
       </div>`).join('');
    list.querySelectorAll('.cmdk__item').forEach((el) => {
      el.addEventListener('click', () => runCmd(Number(el.dataset.idx)));
      el.addEventListener('mousemove', () => {
        cmdActive = Number(el.dataset.idx);
        renderCmdItems();
      });
    });
  }

  function onCmdKey(e) {
    if (e.key === 'Escape') { closeCmdk(); return; }
    if (e.key === 'ArrowDown') { e.preventDefault(); cmdActive = Math.min(cmdActive + 1, cmdFiltered.length - 1); renderCmdItems(); }
    if (e.key === 'ArrowUp') { e.preventDefault(); cmdActive = Math.max(cmdActive - 1, 0); renderCmdItems(); }
    if (e.key === 'Enter') { e.preventDefault(); runCmd(cmdActive); }
  }

  function runCmd(i) {
    const c = cmdFiltered[i];
    if (!c) return;
    closeCmdk();
    if (c.href) { window.location.href = c.href; }
    if (c.action) { c.action(); }
  }

  function openCmdk() {
    buildCmdk();
    const root = document.querySelector('.cmdk');
    root.dataset.open = 'true';
    cmdOpen = true;
    cmdActive = 0;
    cmdFiltered = COMMANDS.slice();
    renderCmdItems();
    const input = root.querySelector('.cmdk__input');
    input.value = '';
    setTimeout(() => input.focus(), 30);
  }

  function closeCmdk() {
    const root = document.querySelector('.cmdk');
    if (root) root.dataset.open = 'false';
    cmdOpen = false;
  }

  // HTML onclick için dışa aç
  window.bitOpenCmdk = openCmdk;
  window.bitCloseCmdk = closeCmdk;

  // ── Klavye kısayolları ─────────────────────────────────────────────────
  document.addEventListener('keydown', function (e) {
    const tag = (e.target.tagName || '').toLowerCase();
    const typing = tag === 'input' || tag === 'textarea' || e.target.isContentEditable;

    // ⌘K / Ctrl+K → komut paleti
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      cmdOpen ? closeCmdk() : openCmdk();
      return;
    }
    if (typing) return;

    // g d p → panel, g v → vakalar, g r → randevular (ardışık)
    if (e.key === '?') { openCmdk(); return; }
    if (e.key === '/') { e.preventDefault(); openCmdk(); return; }
  });

  // ── HTMX entegrasyonu ──────────────────────────────────────────────────
  document.addEventListener('htmx:afterSwap', function (e) {
    const trigger = e.detail.xhr && e.detail.xhr.getResponseHeader('HX-Trigger');
    if (trigger) {
      try {
        const data = JSON.parse(trigger);
        if (data.toast) bitToast(data.toast.message, data.toast.kind || 'ok');
      } catch (err) { /* yoksay */ }
    }
  });

  // JSON yanıtları DOM'a yazılmaz — toast + tazeleme afterRequest'te yapılır.
  document.addEventListener('htmx:beforeSwap', function (e) {
    const ct = e.detail.xhr && e.detail.xhr.getResponseHeader('Content-Type');
    if (ct && ct.indexOf('application/json') === 0) e.detail.shouldSwap = false;
  });

  // Başarılı POST/PUT/DELETE sonrası: toast + ilgili kapsayıcıyı tazele.
  document.addEventListener('htmx:afterRequest', function (e) {
    const xhr = e.detail.xhr;
    const method = (e.detail.requestConfig && e.detail.requestConfig.verb || 'get').toLowerCase();
    if (!xhr || method === 'get') return;
    if (xhr.status < 200 || xhr.status >= 300) return;

    const el = e.detail.elt || (e.detail.requestConfig && e.detail.requestConfig.elt);
    const form = el && el.closest ? (el.tagName === 'FORM' ? el : el.closest('form')) : null;
    if (form) form.reset();

    // Toast: sunucu HX-Trigger vermediyse yerel etiket/genel mesaj
    if (!xhr.getResponseHeader('HX-Trigger')) {
      bitToast(el && el.getAttribute('data-success') || 'Kaydedildi', 'ok');
    }

    // Modal/form panelleri kapat
    const dlg = el && el.closest ? el.closest('dialog') : null;
    if (dlg && dlg.open) dlg.close();

    const scope = el && el.closest ? el.closest('[data-refresh]') : null;
    if (!scope) return;
    const url = scope.getAttribute('data-refresh') || window.location.href;
    refreshScope(scope, url);
  });

  // Aynı URL'den sadece [data-refresh] kapsayıcısını çek ve değiştir.
  function refreshScope(scope, url) {
    fetch(url, { headers: { 'X-Requested-With': 'XMLHttpRequest' } })
      .then(function (res) { return res.text(); })
      .then(function (html) {
        const doc = new DOMParser().parseFromString(html, 'text/html');
        const fresh = doc.querySelector('[data-refresh]');
        if (fresh) {
          htmx.process(fresh);
          scope.replaceWith(fresh);
        } else {
          window.location.reload();
        }
      })
      .catch(function () { /* sessiz: toast zaten gösterildi */ });
  }

  // Hata gövdesinden Türkçe mesajı çıkar; yoksa durum koduna düş.
  function errText(xhr) {
    try {
      const data = JSON.parse(xhr.responseText);
      if (data && data.error) return data.error;
    } catch (err) { /* yoksay */ }
    return 'İşlem başarısız (HTTP ' + (xhr.status || '?') + ')';
  }

  document.addEventListener('htmx:responseError', function (e) {
    bitToast(errText(e.detail.xhr), 'err');
  });

  // buton meşguliyeti: çift POST engeli
  document.addEventListener('htmx:beforeRequest', function (e) {
    const el = e.detail.elt;
    const btn = el && el.closest ? el.closest('button') : null;
    if (btn) btn.classList.add('is-busy');
  });
  document.addEventListener('htmx:afterRequest', function (e) {
    const el = e.detail.elt;
    const btn = el && el.closest ? el.closest('button') : null;
    if (btn) btn.classList.remove('is-busy');
  });

  // İstek öncesi normalizasyon:
  //  1. yoldaki {case_id} rozetini form alanından doldur
  //  2. datetime-local / date → RFC3339
  //  3. "1.234,56" TRY alanları → *_minor kuruş
  document.addEventListener('htmx:configRequest', function (e) {
    const p = e.detail.parameters || {};

    if (p.case_id && e.detail.path && e.detail.path.indexOf('{case_id}') >= 0) {
      e.detail.path = e.detail.path.replace('{case_id}', encodeURIComponent(p.case_id));
      delete p.case_id;
    }

    ['starts_at', 'deadline', 'ends_at'].forEach(function (k) {
      const v = p[k];
      if (!v) return;
      if (/^\d{4}-\d{2}-\d{2}$/.test(v)) { p[k] = v + 'T00:00:00Z'; return; }
      const d = new Date(v); // datetime-local ("2026-12-09T14:30")
      if (!isNaN(d)) p[k] = d.toISOString();
    });

    function toMinor(raw) {
      const n = parseFloat(String(raw).replace(/\./g, '').replace(',', '.'));
      return isNaN(n) ? null : Math.round(n * 100);
    }
    if (p.amount_tr !== undefined) {
      const m = toMinor(p.amount_tr);
      if (m === null || m < 100) { bitToast('Geçerli bir tutar girin (en az 1,00 TL)', 'err'); e.preventDefault(); return; }
      p.amount_minor = m; delete p.amount_tr;
    }
    if (p.goal_tr !== undefined) {
      const m = toMinor(p.goal_tr);
      if (m === null || m < 100) { bitToast('Geçerli bir hedef girin (en az 1,00 TL)', 'err'); e.preventDefault(); return; }
      p.goal_minor = m; delete p.goal_tr;
    }

    // anonim / publish / activate checkbox → "1"
    ['anonymous', 'publish', 'activate'].forEach(function (k) {
      if (p[k] === 'on') p[k] = '1';
    });
  });

  // ── Zaman çizelgesi: ay kaydırıcı ────────────────────────────────────
  window.bitScrollToMonth = function (idx) {
    const track = document.getElementById('tl-track');
    if (!track) return;
    const month = track.querySelectorAll('.tlm')[idx];
    if (!month) return;
    month.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: 'center' });
    month.style.transition = 'transform .4s cubic-bezier(.34,1.56,.64,1)';
    month.style.transform = 'scale(1.015)';
    setTimeout(() => { month.style.transform = ''; }, 420);
    // scrub thumb güncelle
    const cells = document.querySelectorAll('.scrub__cell').length || 1;
    const thumb = document.querySelector('.scrub__thumb');
    if (thumb) thumb.style.transform = `translateX(${(idx / cells) * 100}%)`;
    bitToast(month.getAttribute('aria-label') || 'Ay', 'ok', 1400);
  };

  // ── Grafik hover: gün noktası takibi ─────────────────────────────────
  function bindPlots() {
    document.querySelectorAll('.rc__plot').forEach(function (plot) {
      if (plot.dataset.bound) return;
      plot.dataset.bound = '1';
      const mark = plot.querySelector('.rc__mark');
      const tip = plot.querySelector('.rc__tip b');
      const label = plot.querySelector('.rc__mark small');
      const card = plot.closest('.tlcard');
      const series = card ? JSON.parse(card.dataset.series || 'null') : null;
      if (!mark) return;

      function move(ev) {
        mark.style.opacity = '1';
        const rect = plot.getBoundingClientRect();
        const x = Math.min(Math.max(ev.clientX - rect.left, 0), rect.width);
        const pct = rect.width ? x / rect.width : 0.5;
        mark.style.left = (pct * 100) + '%';
        if (series && series.Days && series.Days.length) {
          const idx = Math.min(series.Days.length - 1, Math.round(pct * (series.Days.length - 1)));
          if (tip) tip.textContent = series.Days[idx];
          if (label && series.DayLabels && series.DayLabels[idx]) label.textContent = series.DayLabels[idx];
        }
      }
      plot.addEventListener('mousemove', move);
      plot.addEventListener('mouseleave', function () {
        mark.style.opacity = '';
        mark.style.left = '50%';
        if (series && series.Days && series.Days.length) {
          const mid = Math.floor(series.Days.length / 2);
          if (tip) tip.textContent = series.Days[mid];
          if (label && series.DayLabels && series.DayLabels[mid]) label.textContent = series.DayLabels[mid];
        }
      });
    });
  }

  document.addEventListener('DOMContentLoaded', function () {
    buildCmdk();
    bindPlots();
  });
  document.addEventListener('htmx:afterSwap', bindPlots);
})();
