const orange = getComputedStyle(document.documentElement).getPropertyValue('--orange').trim() || '#c2410c';

document.querySelectorAll('[data-toggle-password]').forEach((button) => {
  button.addEventListener('click', () => {
    const input = document.getElementById(button.dataset.togglePassword);
    const visible = input.type === 'password';
    input.type = visible ? 'text' : 'password';
    button.setAttribute('aria-pressed', String(visible));
    button.setAttribute('aria-label', visible ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi');
    button.querySelector('i').className = visible ? 'fa-regular fa-eye-slash' : 'fa-regular fa-eye';
  });
});

document.querySelector('[data-help-login]')?.addEventListener('click', () => {
  if (window.Swal) Swal.fire({ title: 'Butuh bantuan masuk?', text: 'Hubungi superadmin atau admin store Anda untuk bantuan akses akun.', icon: 'info', confirmButtonText: 'Mengerti', confirmButtonColor: orange });
  else window.alert('Hubungi admin store Anda untuk bantuan akses akun.');
});

document.querySelectorAll('[data-submit-loading]').forEach((form) => {
  form.addEventListener('submit', () => {
    const button = form.querySelector('button[type="submit"]');
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
    button.querySelector('span').textContent = 'Memproses…';
  });
});

const sidebarButton = document.querySelector('[data-open-sidebar]');
const overlay = document.querySelector('[data-close-sidebar]');
const sidebarElement = document.querySelector('#sidebar');
const sidebarMedia = window.matchMedia('(max-width: 800px)');
function syncSidebarAccess() {
  if (sidebarElement) sidebarElement.inert = sidebarMedia.matches && !document.body.classList.contains('sidebar-open');
}
function sidebar(open) {
  document.body.classList.toggle('sidebar-open', open);
  if (overlay) overlay.hidden = !open;
  sidebarButton?.setAttribute('aria-expanded', String(open));
  syncSidebarAccess();
  if (open) document.querySelector('.sidebar a')?.focus();
  else sidebarButton?.focus();
}
sidebarButton?.addEventListener('click', () => sidebar(true));
overlay?.addEventListener('click', () => sidebar(false));
document.addEventListener('keydown', (event) => { if (event.key === 'Escape' && document.body.classList.contains('sidebar-open')) sidebar(false); });
document.addEventListener('keydown', (event) => {
  if (event.key !== 'Tab' || !document.body.classList.contains('sidebar-open')) return;
  const links = [...sidebarElement.querySelectorAll('a[href], button')];
  const first = links[0];
  const last = links.at(-1);
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
});
sidebarMedia.addEventListener('change', () => {
  if (!sidebarMedia.matches) { document.body.classList.remove('sidebar-open'); if (overlay) overlay.hidden = true; sidebarButton?.setAttribute('aria-expanded', 'false'); }
  syncSidebarAccess();
});
syncSidebarAccess();
const storePicker = document.querySelector('.store-picker');
if (storePicker) {
  document.addEventListener('click', (event) => {
    if (!storePicker.contains(event.target)) storePicker.open = false;
  });
  storePicker.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && storePicker.open) {
      storePicker.open = false;
      storePicker.querySelector('summary').focus();
    }
  });
}

document.querySelector('[data-logout]')?.addEventListener('submit', async (event) => {
  if (!window.Swal) return;
  event.preventDefault();
  const result = await Swal.fire({ title: 'Keluar dari workspace?', text: 'Anda dapat masuk kembali kapan saja.', icon: 'question', showCancelButton: true, confirmButtonText: 'Ya, keluar', cancelButtonText: 'Tetap di sini', confirmButtonColor: orange, cancelButtonColor: '#aaa197', reverseButtons: true });
  if (result.isConfirmed) event.target.submit();
});

window.addEventListener('pageshow', () => {
  document.querySelectorAll('[data-submit-loading] button[type="submit"]').forEach((button) => {
    if (button.disabled) window.location.reload();
  });
});

document.querySelectorAll('[data-store-status]').forEach((form) => {
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const active = form.dataset.storeActive === '1';
    const title = active ? 'Nonaktifkan store?' : 'Aktifkan store?';
    const text = active
      ? `${form.dataset.storeName} akan dikeluarkan dari pilihan store. Riwayat transaksi tetap tersimpan.`
      : `${form.dataset.storeName} akan tersedia kembali pada pilihan store.`;
    const accepted = window.Swal
      ? (await Swal.fire({ title, text, icon: 'question', showCancelButton: true, confirmButtonText: active ? 'Ya, nonaktifkan' : 'Ya, aktifkan', cancelButtonText: 'Batal', confirmButtonColor: orange, cancelButtonColor: '#aaa197', reverseButtons: true })).isConfirmed
      : window.confirm(`${title}\n${text}`);
    if (accepted) { form.querySelector('button').disabled = true; form.submit(); }
  });
});

document.querySelectorAll('[data-preview-input]').forEach((input) => {
  const update = () => {
    const preview = document.querySelector(`[data-preview="${input.dataset.previewInput}"]`);
    let value = input.value.trim();
    if (input.dataset.previewInput === 'code') value = value.toUpperCase();
    if (preview) preview.textContent = value || preview.dataset.default;
    if (input.dataset.previewInput === 'receipt_footer') {
      const counter = document.querySelector('[data-footer-count]');
      if (counter) counter.textContent = [...input.value].length;
    }
  };
  input.addEventListener('input', update);
  update();
});

document.querySelector('[data-store-filter] select')?.addEventListener('change', (event) => event.target.form.requestSubmit());
const storeSuccess = document.querySelector('[data-store-success] span')?.textContent;
if (storeSuccess && window.Swal) Swal.fire({ toast: true, position: 'top-end', icon: 'success', title: storeSuccess, showConfirmButton: false, timer: 4000, timerProgressBar: true });

document.querySelectorAll('form[data-confirm-title]').forEach((form) => {
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const title = form.dataset.confirmTitle;
    const text = form.dataset.confirmText || 'Perubahan akan disimpan pada aplikasi.';
    const accepted = window.Swal
      ? (await Swal.fire({ title, text, icon: 'question', showCancelButton: true, confirmButtonText: 'Ya, lanjutkan', cancelButtonText: 'Batal', confirmButtonColor: orange, cancelButtonColor: '#64748b', reverseButtons: true })).isConfirmed
      : window.confirm(`${title}\n${text}`);
    if (accepted) { form.querySelector('button[type="submit"]').disabled = true; form.submit(); }
  });
});

function updatePermissionSelections() {
  const count = document.querySelectorAll('input[name="permissions"]:checked').length;
  document.querySelectorAll('[data-permission-count]').forEach((element) => { element.textContent = count; });
  document.querySelectorAll('[data-select-group]').forEach((button) => {
    const fields = [...button.closest('fieldset').querySelectorAll('input[type="checkbox"]')];
    button.textContent = fields.length && fields.every((field) => field.checked) ? 'Batalkan semua' : 'Pilih semua';
  });
}
document.querySelectorAll('[data-select-group]').forEach((button) => {
  button.addEventListener('click', () => {
    const fields = [...button.closest('fieldset').querySelectorAll('input[type="checkbox"]')];
    const selected = fields.every((field) => field.checked);
    fields.forEach((field) => { field.checked = !selected; });
    updatePermissionSelections();
  });
});
document.querySelectorAll('input[name="permissions"]').forEach((field) => field.addEventListener('change', updatePermissionSelections));
updatePermissionSelections();

const globalAccount = document.querySelector('[data-global-account]');
const initialAssignment = document.querySelector('[data-initial-assignment]');
function updateGlobalAccount() {
  if (!globalAccount || !initialAssignment) return;
  initialAssignment.hidden = globalAccount.checked;
  initialAssignment.querySelectorAll('select').forEach((field) => { field.disabled = globalAccount.checked; });
}
globalAccount?.addEventListener('change', updateGlobalAccount);
updateGlobalAccount();
const rateEditor = document.querySelector('#rate-editor');
document.querySelectorAll('[data-edit-rate]').forEach((button) => {
  button.addEventListener('click', () => {
    const form = rateEditor.querySelector('form');
    for (const field of ['id', 'name', 'amount', 'active', 'version', 'icon']) {
      form.elements.namedItem(field).value = button.dataset[field];
    }
    rateEditor.showModal();
  });
});
document.querySelector('[data-close-rate]')?.addEventListener('click', () => rateEditor.close());
document.querySelectorAll('[data-delete-rate]').forEach((form) => {
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (window.Swal) {
      const result = await Swal.fire({title: 'Hapus tarif parkir?', text: 'Tarif yang sudah digunakan dalam transaksi hanya dapat dinonaktifkan.', icon: 'warning', showCancelButton: true, confirmButtonText: 'Hapus', cancelButtonText: 'Batal', confirmButtonColor: orange});
      if (result.isConfirmed) form.submit();
    } else if (window.confirm('Hapus tarif parkir ini?')) form.submit();
  });
});
document.querySelector('[data-add-rate]')?.addEventListener('click', () => {
  const form = rateEditor.querySelector('form');
  form.reset();
  form.elements.namedItem('id').value = '';
  form.elements.namedItem('version').value = '';
  rateEditor.querySelector('[data-rate-title]').textContent = 'Tambah tarif parkir';
  rateEditor.showModal();
});
document.querySelectorAll('[data-edit-rate]').forEach((button) => {
  button.addEventListener('click', () => {
    rateEditor.querySelector('[data-rate-title]').textContent = 'Edit tarif parkir';
  });
});
