
// Menu
const menu = document.querySelector('.menu'), nav = document.getElementById('navigation');

const openMenu = open => { menu.setAttribute('aria-expanded', open); nav.classList.toggle('open', open); };
menu.onclick = () => openMenu(menu.getAttribute('aria-expanded') !== 'true');
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && menu.getAttribute('aria-expanded') === 'true') { openMenu(false); menu.focus(); }
});

// Copy buttons: commands, and every code block that names a file or is a shell command
async function copy(button, text, source) {
  try { await navigator.clipboard.writeText(text); button.textContent = 'Copied'; }
  catch { getSelection().selectAllChildren(source); button.textContent = 'Selected'; }
  setTimeout(() => { button.textContent = 'Copy'; }, 1800);
}
for (const box of document.querySelectorAll('[data-copy]')) {
  let button = box.querySelector(':scope > button');
  if (!button) { button = document.createElement('button'); button.type = 'button'; button.textContent = 'Copy'; box.append(button); }
  const source = box.querySelector('pre, code');
  button.hidden = false;
  button.onclick = () => copy(button, source.textContent.trimEnd() + (box.matches('.cmd') ? '' : '\n'), source);
}

// On a narrow screen the contents wait until asked
if (matchMedia('(max-width:860px)').matches) for (const list of document.querySelectorAll('.side-nav details, .toc details')) list.open = false;

// What scrolls sideways can be scrolled from the keyboard
for (const el of document.querySelectorAll('pre, table, .cmd code')) if (el.scrollWidth > el.clientWidth) el.tabIndex = 0;

// Search: an index of pages, headings and reference entries, loaded on first use
const dialog = document.getElementById('search'), input = dialog.querySelector('input');
const hits = document.getElementById('hits'), said = dialog.querySelector('[role=status]');
let index, at = 0;
async function openSearch() {
  if (!dialog.open) dialog.showModal();
  input.select();
  if (!index) {
    try { index = await (await fetch(dialog.dataset.index)).json(); }
    catch { said.textContent = 'The search index did not load. Check the connection and open search again.'; return; }
  }
  find();
}
function score(entry, words) {
  const title = entry.t.toLowerCase(), more = (entry.d + ' ' + (entry.k || '')).toLowerCase();
  let sum = entry.w || 0;
  for (const word of words) {
    const i = title.indexOf(word);
    if (i === 0) sum += title.length === word.length || /[^\w-]/.test(title[word.length]) ? 14 : 9;
    else if (i > 0) sum += /\W/.test(title[i - 1]) ? 7 : 3;
    else if (more.includes(word)) sum += entry.first ? 10 : 2;
    else return 0;
  }
  return sum;
}
function find() {
  const query = input.value.trim().toLowerCase(), words = query.split(/\s+/).filter(Boolean);
  const found = words.length
    ? index.map(e => [score(e, words), e]).filter(([s]) => s).sort((a, b) => b[0] - a[0] || a[1].t.length - b[1].t.length).slice(0, 12).map(([, e]) => e)
    : index.filter(e => e.first);
  hits.replaceChildren(...found.map((e, i) => {
    const row = document.createElement('li'), link = document.createElement('a'), name = document.createElement('b'), about = document.createElement('span');
    row.id = 'hit-' + i; row.setAttribute('role', 'option'); link.href = e.u; link.tabIndex = -1;
    name.textContent = e.t;
    if (e.pending) {
      const badge = document.createElement('small');
      badge.className = 'unreleased';
      badge.textContent = 'Unreleased';
      name.append(' ', badge);
    }
    about.textContent = e.d; link.append(name, about); row.append(link);
    return row;
  }));
  said.textContent = found.length ? '' : `Nothing matches “${input.value.trim()}”. Try the name of a function, a flag, or what you are testing.`;
  select(0);
}
function select(i) {
  const rows = [...hits.children];
  at = Math.max(0, Math.min(i, rows.length - 1));
  rows.forEach((row, j) => row.setAttribute('aria-selected', j === at));
  if (rows[at]) { input.setAttribute('aria-activedescendant', rows[at].id); rows[at].scrollIntoView({block: 'nearest'}); }
  else input.removeAttribute('aria-activedescendant');
}
input.oninput = () => index && find();
input.onkeydown = e => {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); select(at + (e.key === 'ArrowDown' ? 1 : -1)); }
  if (e.key === 'Enter') { e.preventDefault(); hits.children[at]?.firstChild.click(); }
};
hits.onclick = () => dialog.close();
dialog.onclick = e => { if (e.target === dialog) dialog.close(); };
for (const button of document.querySelectorAll('[data-search]')) { button.hidden = false; button.onclick = openSearch; }
document.addEventListener('keydown', e => {
  const typing = e.target.closest('input, textarea, select, [contenteditable]');
  if ((e.key === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey) || (e.key === 'k' && (e.metaKey || e.ctrlKey))) { e.preventDefault(); openSearch(); }
});
