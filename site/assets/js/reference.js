{
  // Filter: every row and heading whose name holds the query, in place.
  const field = document.getElementById('lookup'), said = document.getElementById('matches');
  const sections = [...document.querySelectorAll('.ref-section')];
  const rows = sections.flatMap(s => [...s.querySelectorAll('tbody tr')]);
  const name = row => row.cells[0].textContent.trim();
  document.getElementById('finder').hidden = false;

  function filter() {
    const query = field.value.trim().toLowerCase();
    document.querySelector('.ref-content').classList.toggle('filtering', !!query);
    for (const row of rows) row.classList.toggle('hit', !!query && name(row).toLowerCase().includes(query));
    for (const table of document.querySelectorAll('.ref-table')) table.classList.toggle('hit', !!table.querySelector('tr.hit'));
    for (const s of sections) s.classList.toggle('hit', !!s.querySelector('tr.hit'));
    const n = document.querySelectorAll('tr.hit').length;
    said.textContent = !query ? '' : n ? `${n} ${n === 1 ? 'entry' : 'entries'}` : 'No entry has that in its name.';
  }
  field.oninput = filter;
  field.onkeydown = e => { if (e.key === 'Escape') { field.value = ''; filter(); } };

  // The site search links here as ?entry=Equal#assertions
  const wanted = new URLSearchParams(location.search).get('entry');
  const row = wanted && rows.find(r => name(r) === wanted);
  const show = () => { row.focus({preventScroll: true}); row.scrollIntoView({block: 'center'}); };
  if (row) {
    row.classList.add('found');
    row.tabIndex = -1;
    show();
    // The browser goes to the #section after loading, and fonts move the rows.
    addEventListener('load', () => document.fonts.ready.then(() => setTimeout(show, 50)));
  }

  // Where the reader is
  const links = new Map([...document.querySelectorAll('.toc a')].map(a => [a.hash.slice(1), a]));
  const watch = new IntersectionObserver(entries => {
    for (const e of entries) if (e.isIntersecting) {
      for (const a of links.values()) a.removeAttribute('aria-current');
      links.get(e.target.id)?.setAttribute('aria-current', 'true');
    }
  }, {rootMargin: '-10% 0px -80%'});
  for (const s of sections) watch.observe(s);
}
