{
  const $ = (s, in_ = document) => in_.querySelector(s), $$ = (s, in_ = document) => [...in_.querySelectorAll(s)];
  const calm = matchMedia('(prefers-reduced-motion:reduce)').matches;

  // The console: pick an example, run it. On a narrow screen one framework shows at a time.
  const tour = $('#tour'), why = $('.why', tour), panels = $('.panels', tour), cases = $$('.case', tour);
  const pane = side => { panels.dataset.p = side; $(`[name=pane][value=${side}]`, tour).checked = true; };
  const rest = () => { tour.classList.remove('ran'); why.textContent = 'Choose an example to compare the recorded results.'; };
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
    $$('.pane .chip', tour).forEach((c, i) => { const v = c.textContent = now.dataset['lr'[i]]; c.className = `chip ${v === 'ok' ? 'ok' : 'no'}`; });
    if (getComputedStyle($('.pane', tour)).display !== 'none') { pane('l'); turn = setTimeout(() => pane('r'), 1100); }
    const below = $('.res', now).getBoundingClientRect().bottom + 90 - innerHeight;
    if (below > 0) scrollBy({top: below, behavior: calm ? 'auto' : 'smooth'});
  };

  // A name in the code and the same name in the report
  const light = w => $$('mark').forEach(m => m.classList.toggle('on', m.dataset.w === w));
  for (const m of $$('mark')) { m.onmouseenter = m.onclick = () => light(m.dataset.w); m.onmouseleave = () => light(); }
}
