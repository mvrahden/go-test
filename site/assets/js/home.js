{
  const $ = (s, in_ = document) => in_.querySelector(s), $$ = (s, in_ = document) => [...in_.querySelectorAll(s)];
  const calm = matchMedia('(prefers-reduced-motion:reduce)').matches;

  // The console: pick a mistake, run it. On a narrow screen one framework shows at a time.
  const tour = $('#tour'), why = $('.why', tour), panels = $('.panels', tour), cases = $$('.case', tour);
  const pane = side => { panels.dataset.p = side; $(`[name=pane][value=${side}]`, tour).checked = true; };
  const rest = () => { tour.classList.remove('ran'); why.textContent = 'The same mistake, written for both. Run it.'; };
  for (const input of $$('[name=case]', tour)) {
    const show = () => { if (input.checked) cases.forEach((c, i) => c.classList.toggle('on', i === +input.value)); };
    input.addEventListener('change', () => { show(); rest(); });
    show(); // a reload keeps the choice
  }
  for (const input of $$('[name=pane]', tour)) input.addEventListener('change', () => pane(input.value));
  pane('l');
  let turn;
  $('.fire', tour).onclick = () => {
    clearTimeout(turn);
    tour.classList.remove('ran'); void tour.offsetWidth; tour.classList.add('ran');
    const now = $('.case.on', tour);
    why.textContent = now.dataset.why;
    if (getComputedStyle($('.pane', tour)).display !== 'none') { pane('l'); turn = setTimeout(() => pane('r'), 1100); }
    const below = $('.res', now).getBoundingClientRect().bottom + 90 - innerHeight;
    if (below > 0) scrollBy({top: below, behavior: calm ? 'auto' : 'smooth'});
  };

  // A name in the code and the same name in the report
  const light = w => $$('mark').forEach(m => m.classList.toggle('on', m.dataset.w === w));
  for (const m of $$('mark')) { m.onmouseenter = m.onclick = () => light(m.dataset.w); m.onmouseleave = () => light(); }

  // Delivery is free from 50. Each test compares the moved limit with that rule.
  const plot = $('.plot svg'), cut = $('.plot input'), said = $('.plot p'), tests = [10, 80];
  const range = (from, to) => from === to ? `an order of ${from} is` : `orders from ${from} to ${to} are`;
  function draw() {
    const limit = +cut.value, width = plot.clientWidth, x = v => 8 + (v - 1) / 98 * (width - 16);
    const failing = tests.filter(t => t >= limit !== t >= 50), a = x(Math.min(limit, 50)), b = x(Math.max(limit, 50));
    plot.setAttribute('viewBox', `0 0 ${width} 170`);
    plot.innerHTML = `<rect x="${a}" y="52" width="${b - a}" height="76" fill="var(--bad)" opacity=".16"/><path d="M8 128H${width - 8}" stroke="var(--line2)"/>`
      + [1, 25, 50, 75, 99].map(n => `<path d="M${x(n)} 128v6" stroke="var(--line2)"/><text x="${x(n)}" y="154" text-anchor="middle" fill="var(--faint)">${n}</text>`).join('')
      + `<path d="M${x(50)} 52v76" stroke="var(--faint)" stroke-dasharray="3 4"/><path d="M${x(limit)} 30v98" stroke="var(--text)" stroke-width="2"/><text x="${x(limit)}" y="18" text-anchor="${limit > 85 ? 'end' : limit < 15 ? 'start' : 'middle'}" fill="var(--text)">total &gt;= ${limit}</text>`
      + tests.map(t => { const bad = failing.includes(t), c = `var(--${bad ? 'bad' : 'good'})`; return `<circle cx="${x(t)}" cy="128" r="7" fill="${c}" stroke="var(--card)" stroke-width="3"/><text x="${x(t)}" y="106" text-anchor="middle" fill="${c}">${t} ${bad ? 'fails' : 'passes'}</text>`; }).join('');
    said.textContent = limit === 50 ? 'This is the rule as intended. Move it.'
      : failing.length ? `The test at ${failing[0]} catches it.`
      : `Both tests pass, and ${limit > 50 ? range(50, limit - 1) : range(limit, 49)} charged wrong.`;
  }
  cut.oninput = draw;
  addEventListener('resize', draw);
  draw();
}
