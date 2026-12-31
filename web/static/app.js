(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  // the form of a criterion shows only the fields that belong to its kind
  const f = document.querySelector('[data-critform]');
  if (f) {
    const show = () => {
      const must = f.elements.must.value === '1', kind = f.elements.kind.value;
      const is = { weigh: !must, must, number: kind === 'number', limit: kind !== 'yesno' };
      f.querySelectorAll('[data-for]').forEach(e => { e.hidden = !e.dataset.for.split(' ').every(k => is[k]); });
    };
    f.addEventListener('change', show); show();
  }
  // marked words of a source go into the form as the quotation
  const paper = document.getElementById('paper'), fact = document.getElementById('factform');
  if (paper && fact) document.addEventListener('mouseup', () => {
    const s = getSelection(); if (!s.rangeCount || s.isCollapsed || !paper.contains(s.anchorNode) || !paper.contains(s.focusNode)) return;
    const t = s.toString().trim(); if (t.length > 2 && t.length < 4000) fact.elements.quote.value = t;
  });
  // while the model works, the page looks now and then whether the answer has come, unless somebody is typing
  if (document.querySelector('[data-wait]')) {
    let n = 0;
    const look = async () => {
      n++;
      try {
        const t = await (await fetch(location.href)).text();
        if (!t.includes('data-wait')) {
          const busy = [...document.querySelectorAll('main textarea, main input:not([type=hidden])')].some(e => e.type === 'radio' || e.type === 'checkbox' ? e.checked !== e.defaultChecked : e.value !== e.defaultValue);
          if (!busy) return location.reload();
          const p = document.querySelector('[data-wait]'); p.textContent = 'The model has answered. Save what you are writing, then load the page again.'; return;
        }
      } catch {}
      if (n < 150) setTimeout(look, 1500 + n * 50);
    };
    setTimeout(look, 1200);
  }
})();
