function enableCopy(button, source, feedback) {
  let dismiss;
  button.hidden = false;
  button.onclick = async () => {
    try {
      await navigator.clipboard.writeText(source.textContent.trim());
      feedback.textContent = 'Copied';
    } catch {
      const range = document.createRange();
      range.selectNodeContents(source);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      feedback.textContent = 'Selected · copy manually';
    }
    clearTimeout(dismiss);
    dismiss = setTimeout(() => { feedback.textContent = ''; }, 2500);
  };
}

const install = document.querySelector('.install');
if (install) {
  enableCopy(install.querySelector('button'), install.querySelector('code'), install.querySelector('output'));
}

for (const block of document.querySelectorAll('.quickstart .code-block')) {
  const code = block.querySelector('pre code');
  if (!code || code.dataset.lang === 'text') continue;
  const bar = document.createElement('div');
  bar.className = 'copy-bar';
  bar.textContent = code.dataset.lang === 'go' ? 'settings_test.go' : 'Terminal';
  const feedback = document.createElement('output');
  const button = document.createElement('button');
  button.textContent = 'Copy';
  bar.append(feedback, button);
  block.prepend(bar);
  enableCopy(button, code, feedback);
}
