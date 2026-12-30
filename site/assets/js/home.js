{
  const toggle = document.getElementById('toggle');
  for (const part of document.querySelectorAll('[data-run=fail], [data-check=loose]')) part.hidden = true;
  let broken = false;
  toggle.hidden = false;
  toggle.onclick = () => {
    broken = !broken;
    toggle.textContent = broken ? 'Restore the check ↶' : 'Break one check →';
    for (const part of document.querySelectorAll('[data-run]')) {
      part.hidden = part.dataset.run !== (broken ? 'fail' : 'pass');
    }
  };

  const choice = document.querySelector('.choice');
  const buttons = choice.querySelectorAll('[data-edit]');
  choice.hidden = false;
  for (const button of buttons) {
    button.onclick = () => {
      for (const other of buttons) other.setAttribute('aria-pressed', other === button);
      for (const part of document.querySelectorAll('[data-check]')) {
        part.hidden = part.dataset.check !== button.dataset.edit;
      }
    };
  }

  // The links still work as ordinary links without dialog support.
  const quick = document.getElementById('quickstart');
  if (quick.showModal) {
    for (const link of document.querySelectorAll('[data-quick], .mast .start')) {
      link.onclick = e => {
        if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
        e.preventDefault();
        quick.showModal();
        quick.scrollTop = link.hash ? document.getElementById('save-suite').offsetTop - 65 : 0;
      };
    }
  }
}
