// The tour models just the choices on the page. Go runs in the linked examples.
const tour = document.querySelector('#tour');
const stages = tour.querySelector('.stages');
const panels = tour.querySelectorAll('section');
const field = id => tour.querySelector('#' + id);
const show = (id, value) => { field(id).textContent = value; };

function selectStage(name, focus) {
  const panel = field('tour-' + name);
  for (const section of panels) section.hidden = section !== panel;
  for (const button of stages.children) {
    const active = button.getAttribute('aria-controls') === panel.id;
    button.setAttribute('aria-pressed', active);
    if (active && focus) button.focus({preventScroll:true});
  }
}

function update() {
  const count = Number(field('quantity').value);
  const total = count * 1.50;
  tour.querySelector('[data-count]').textContent = count;
  show('verdict', total === 3 ? '✓ PASS' : '✗ FAIL');
  field('verdict').classList.toggle('failed', total !== 3);
  show('calculation', count + ' × $1.50 = $' + total.toFixed(2) + ' · Expected $3.00');

  const separate = field('separate').checked;
  show('currency', separate ? 'USD' : 'EUR');
  show('memory', separate
    ? 'Each suite initializes the package independently. B reads the original default.'
    : 'In a single process, running B after A without resetting state leaves the currency set to EUR. This is a comparison with shared memory.');

  const shared = field('shared').checked;
  const servers = field('servers');
  servers.firstElementChild.textContent = shared ? 'LedgerSharedFixture' : 'Accounts server';
  servers.children[1].hidden = shared;
  servers.classList.toggle('separate', !shared);
  show('lifetime', shared
    ? 'One server, two clients. Separate account IDs keep the suites from changing each other’s balances.'
    : 'Two independent servers. Each suite pays for startup and owns its data.');

  const removed = field('patch').value === 'remove';
  field('diff').querySelector('del').textContent = removed
    ? '− gotest.Equal(t, 4.50, c.cart.Total())'
    : '− gotest.Equal(t, 3.00, c.cart.Total())';
  const addition = field('diff').querySelector('ins');
  addition.hidden = removed;
  show('finding', removed
    ? 'Vacuous · 1 → 0 assertions. The test still passes locally, but it no longer checks the combined price.'
    : 'Changed · 1 → 1 assertion. The audit reports the edit. A reviewer needs to spot that the new check accepts a free cart.');

  const ci = field('ci').checked;
  show('mode', ci ? '--ci ' : '');
  show('gate', removed && ci ? '✗ FAIL' : '✓ PASS');
  field('gate').classList.toggle('failed', removed && ci);
  show('reason', !removed
    ? 'The weaker comparison still asserts something. Even in CI, read the diff before accepting an agent’s patch.'
    : ci ? 'CI rejects the test that made no assertion.' : 'The local run warns that one test passed without an assertion.');
}

for (const button of stages.children) {
  button.onclick = () => selectStage(button.getAttribute('aria-controls').slice(5), false);
}
for (const button of tour.querySelectorAll('[data-go]')) {
  button.onclick = () => selectStage(button.dataset.go, true);
}
tour.onchange = update;
update();
selectStage('write', false);
stages.hidden = false;
tour.classList.add('interactive');
