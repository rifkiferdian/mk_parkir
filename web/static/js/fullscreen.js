// Initialize separately so a failure in another POS feature cannot disable this control.
(() => {
  const button = document.querySelector('[data-pos-fullscreen]');
  if (!button) return;

  let pending = false;
  const activeElement = () => document.fullscreenElement || document.webkitFullscreenElement;
  const sync = () => {
    const active = Boolean(activeElement());
    const label = active ? 'Keluar layar penuh' : 'Masuk layar penuh';
    button.disabled = false;
    button.setAttribute('aria-label', label);
    button.setAttribute('aria-pressed', String(active));
    button.title = label + ' / F11 untuk layar penuh browser';
    const text = button.querySelector('[data-fullscreen-label]');
    if (text) text.textContent = active ? 'Keluar layar penuh' : 'Layar penuh';
    const icon = button.querySelector('i');
    if (icon) icon.className = 'fa-solid ' + (active ? 'fa-compress' : 'fa-expand');
  };

  const showFailure = () => {
    const text = 'Chrome belum mengizinkan layar penuh melalui tombol. Tekan F11 (atau Fn + F11 pada laptop) untuk layar penuh browser.';
    if (window.Swal) {
      window.Swal.fire({ title: 'Layar penuh belum tersedia', text, icon: 'info', confirmButtonColor: '#c2410c' });
    } else {
      window.alert(text);
    }
  };

  // Delegation handles clicks on the icon, keyboard badge, and button surface.
  document.addEventListener('click', async (event) => {
    if (!(event.target instanceof Element) || event.target.closest('[data-pos-fullscreen]') !== button) return;
    event.preventDefault();
    if (pending) return;
    pending = true;
    try {
      // Call the API directly from the user gesture before any asynchronous work.
      if (activeElement()) {
        const exit = document.exitFullscreen || document.webkitExitFullscreen;
        if (!exit) throw new Error('Fullscreen unavailable');
        await exit.call(document);
      } else {
        const enter = document.documentElement.requestFullscreen || document.documentElement.webkitRequestFullscreen;
        if (!enter) throw new Error('Fullscreen unavailable');
        await enter.call(document.documentElement);
      }
    } catch {
      showFailure();
    } finally {
      pending = false;
      sync();
    }
  }, { capture: true });

  document.addEventListener('fullscreenchange', sync);
  document.addEventListener('webkitfullscreenchange', sync);
  window.addEventListener('pageshow', sync);
  sync();
})();
