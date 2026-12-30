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

document.querySelectorAll('.profile-menu').forEach((menu) => {
  document.addEventListener('click', (event) => {
    if (menu.open && !menu.contains(event.target)) menu.open = false;
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || event.defaultPrevented || !menu.open ||
        document.querySelector('dialog[open]') || window.Swal?.isVisible()) return;
    event.preventDefault();
    menu.open = false;
    menu.querySelector('summary')?.focus();
  }, { capture: true });
});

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
      if (form.elements.namedItem(field) instanceof HTMLSelectElement) {
        form.elements.namedItem(field).dispatchEvent(new Event("change", {bubbles:true}));
      }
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
const paymentForm = document.querySelector('[data-parking-payment]');
if (paymentForm) {
  const cashInput = paymentForm.elements.namedItem('cash_display');
  const referenceInput = paymentForm.elements.namedItem('payment_reference');
  const cashValue = paymentForm.elements.namedItem('cash');
  const rates = [...paymentForm.querySelectorAll('[name="rate_id"]')];
  const payButton = paymentForm.querySelector('[data-pay-button]');
  const money = (value) => 'Rp ' + new Intl.NumberFormat('id-ID').format(value);
  let submitting = false;
  let paymentApproved = false;
  const paymentConfirmation = document.createElement('dialog');
  paymentConfirmation.className = 'rate-dialog payment-confirmation';
  paymentConfirmation.setAttribute('aria-labelledby', 'payment-confirmation-title');
  paymentConfirmation.innerHTML = `<h2 id="payment-confirmation-title">Konfirmasi pembayaran</h2>
    <p>Periksa kembali nominal sebelum menyimpan transaksi.</p>
    <dl class="receipt-summary">
      <div><dt>Tarif parkir</dt><dd data-confirm-rate></dd></div>
      <div><dt>Metode</dt><dd data-confirm-method></dd></div>
      <div data-confirm-reference-row hidden><dt>No. referensi</dt><dd data-confirm-reference></dd></div>
      <div><dt>Total bayar</dt><dd data-confirm-total></dd></div>
      <div><dt>Uang diterima</dt><dd data-confirm-cash></dd></div>
      <div><dt>Kembalian</dt><dd data-confirm-change></dd></div>
    </dl>
    <p data-confirm-note></p>
    <div class="rate-actions"><button type="button" class="button button-subtle" data-confirm-edit>Perbaiki input <kbd>Esc</kbd></button><button type="button" class="button button-primary" data-confirm-pay>Ya, simpan & cetak <kbd>Enter</kbd></button></div>`;
  document.body.append(paymentConfirmation);
  paymentConfirmation.querySelector('[data-confirm-edit]').addEventListener('click', () => paymentConfirmation.close());
  paymentConfirmation.addEventListener('close', () => { if (!submitting) focusPayment(); });
  paymentConfirmation.querySelector('[data-confirm-pay]').addEventListener('click', () => {
    paymentApproved = true;
    paymentConfirmation.close();
    paymentForm.requestSubmit(payButton);
  });
  function updatePayment() {
    const selected = rates.find((rate) => rate.checked);
    const amount = Number(selected?.dataset.amount || 0);
    const noncash = paymentForm.elements.namedItem('payment_method').value === 'noncash';
    cashInput.disabled = noncash;
    referenceInput.disabled = !noncash;
    referenceInput.required = noncash;
    paymentForm.querySelector('[data-reference-section]').hidden = !noncash;
    const reference = referenceInput.value.trim();
    referenceInput.setCustomValidity(noncash && (!reference || [...reference].length > 100 || /[\x00-\x1f\x7f]/.test(reference)) ? 'Isi nomor referensi non tunai, maksimal 100 karakter.' : '');
    paymentForm.querySelector('[data-cash-section]').hidden = noncash;
    paymentForm.querySelector('[data-noncash-note]').hidden = !noncash;
    paymentForm.querySelector('.payment-change').hidden = noncash;
    const digits = cashInput.value.replaceAll('.', '');
    const cash = noncash ? amount : Number(digits || 0);
    cashValue.value = noncash ? String(amount) : digits;
    paymentForm.querySelector('[data-quoted-amount]').value = String(amount);
    paymentForm.querySelector('[data-payment-total]').textContent = money(amount);
    paymentForm.querySelector('[data-change-label]').textContent = cash < amount ? 'Uang kurang' : 'Kembalian';
    paymentForm.querySelector('[data-payment-change]').textContent = money(Math.abs(cash - amount));
    paymentForm.querySelector('.payment-change').classList.toggle('insufficient', cash < amount);
    payButton.disabled = submitting || !selected || (noncash && !referenceInput.validity.valid) || (!noncash && (cashInput.value === '' || !Number.isSafeInteger(cash) || cash < amount));
    cashInput.setCustomValidity(!noncash && cashInput.value !== '' && (!Number.isSafeInteger(cash) || cash < amount) ? 'Uang diterima harus berupa rupiah bulat dan cukup untuk membayar tarif.' : '');
  }
  function focusPayment() {
    if (cashInput.disabled) { referenceInput.focus(); referenceInput.select(); return; }
    cashInput.focus(); cashInput.select();
  }
  function exactCash() {
    if (cashInput.disabled) { referenceInput.focus(); referenceInput.select(); return; }
    cashInput.value = new Intl.NumberFormat('id-ID').format(Number(rates.find((rate) => rate.checked)?.dataset.amount || 0));
    updatePayment();
    cashInput.focus();
    cashInput.select();
  }
  function focusMethod() {
    paymentForm.querySelector('[name="payment_method"]:checked').focus();
  }
  paymentForm.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter' || event.isComposing) return;
    if (event.target.matches('[name="rate_id"]')) {
      event.preventDefault();
      focusMethod();
    } else if (event.target.matches('[name="payment_method"]')) {
      event.preventDefault();
      focusPayment();
    } else if (event.target === cashInput || event.target === referenceInput) {
      event.preventDefault();
      updatePayment();
      if (!payButton.disabled && paymentForm.reportValidity()) paymentForm.requestSubmit(payButton);
      else event.target.reportValidity();
    }
  });
  cashInput.addEventListener('input', () => {
    const position = cashInput.selectionStart ?? cashInput.value.length;
    const digitsBefore = cashInput.value.slice(0, position).replace(/[^0-9]/g, '').length;
    const digits = cashInput.value.replace(/[^0-9]/g, '').replace(/^0+(?=[0-9])/, '');
    cashInput.value = digits.replace(/([0-9])(?=([0-9]{3})+$)/g, "$1.");
    let caret = 0;
    let count = 0;
    while (caret < cashInput.value.length && count < digitsBefore) {
      if (/[0-9]/.test(cashInput.value[caret])) count++;
      caret++;
    }
    cashInput.setSelectionRange(caret, caret);
  });
  paymentForm.addEventListener('input', updatePayment);
  paymentForm.addEventListener('change', updatePayment);

  document.addEventListener('keydown', (event) => {
    if (event.ctrlKey || event.metaKey || document.querySelector('dialog[open]')) return;
    if (event.altKey && /^[1-9]$/.test(event.key)) {
      const rate = rates[Number(event.key) - 1];
      if (rate) { event.preventDefault(); rate.checked = true; updatePayment(); rate.focus(); }
    }
    if (event.key === 'F1' && !event.altKey && !event.shiftKey) {
      event.preventDefault();
      (rates.find((rate) => rate.checked) || rates[0])?.focus();
    }
    if (event.key === 'F3') { event.preventDefault(); focusPayment(); }
    if (event.key === 'F2' && !event.altKey && !event.shiftKey) { event.preventDefault(); focusMethod(); }
    if (event.key === 'F4') { event.preventDefault(); exactCash(); }
  });
  paymentForm.addEventListener('submit', (event) => {
    if (submitting || payButton.disabled) { event.preventDefault(); return; }
    if (!paymentApproved) {
      event.preventDefault();
      if (paymentConfirmation.open) return;
      const selected = rates.find((rate) => rate.checked);
      const amount = Number(selected.dataset.amount);
      const noncash = paymentForm.elements.namedItem('payment_method').value === 'noncash';
      const cash = Number(cashValue.value);
      const values = {
        rate: selected.closest('label').querySelector('strong').textContent,
        method: noncash ? 'Non tunai' : 'Tunai',
        reference: noncash ? referenceInput.value.trim() : '',
        total: money(amount), cash: money(cash), change: money(cash - amount),
        note: noncash ? 'Pastikan pembayaran non tunai sudah diterima.' : 'Pastikan uang yang diterima sesuai dengan input di atas.',
      };
      for (const [key, value] of Object.entries(values)) paymentConfirmation.querySelector(`[data-confirm-${key}]`).textContent = value;
      paymentConfirmation.querySelector('[data-confirm-reference-row]').hidden = !noncash;
      paymentConfirmation.querySelector('[data-confirm-cash]').closest('div').hidden = noncash;
      paymentConfirmation.querySelector('[data-confirm-change]').closest('div').hidden = noncash;
      paymentConfirmation.showModal();
      paymentConfirmation.querySelector('[data-confirm-pay]').focus();
      return;
    }
    paymentApproved = false;
    submitting = true;
    payButton.disabled = true;
    payButton.textContent = 'Menyimpan pembayaran�';
  });
  window.addEventListener('pageshow', () => { submitting = false; paymentApproved = false; if (paymentConfirmation.open) paymentConfirmation.close(); payButton.innerHTML = 'Bayar sekarang <kbd>Enter</kbd>'; updatePayment(); });
  updatePayment();
}
const printReceipt = document.querySelector('[data-print-receipt]');
if (printReceipt) {
  if (document.body.classList.contains('cashier-app')) document.querySelector('[data-next-payment]')?.focus();
  printReceipt.addEventListener('click', () => window.print());
  if (printReceipt.hasAttribute('data-auto-print')) {
    const receiptURL = new URL(window.location.href);
    receiptURL.searchParams.delete('print');
    window.history.replaceState(null, '', receiptURL.pathname + receiptURL.search + receiptURL.hash);
    const autoPrint = async () => {
      await document.fonts.ready;
      window.print();
    };
    if (document.readyState === 'complete') autoPrint();
    else window.addEventListener('load', autoPrint, { once: true });
  }
  document.addEventListener('keydown', (event) => {
    if (event.ctrlKey || event.altKey || event.metaKey) return;
    if (event.key === 'F8') { event.preventDefault(); window.print(); }
    if (event.key === 'Enter' && event.target !== printReceipt) { event.preventDefault(); window.location.assign(document.querySelector('[data-next-payment]').getAttribute('href')); }
  });
}
// Enhance single-choice fields while preserving native form values and validation.
document.querySelectorAll('select:not([multiple])').forEach((select, index) => {
  if (!('showPopover' in HTMLElement.prototype)) return;
  const wrapper = document.createElement('span');
  wrapper.className = 'select-control';
  select.before(wrapper);
  wrapper.append(select);
  select.classList.add('select-native');
  select.tabIndex = -1;

  const trigger = document.createElement('button');
  trigger.type = 'button';
  trigger.className = 'select-trigger';
  trigger.setAttribute('role', 'combobox');
  trigger.setAttribute('aria-haspopup', 'listbox');
  trigger.setAttribute('aria-expanded', 'false');
  const text = document.createElement('span');
  const chevron = document.createElement('i');
  chevron.className = 'fa-solid fa-chevron-down';
  chevron.setAttribute('aria-hidden', 'true');
  trigger.append(text, chevron);
  wrapper.append(trigger);

  const menu = document.createElement('div');
  menu.className = 'select-menu';
  menu.id = 'select-options-' + index;
  menu.setAttribute('popover', 'auto');
  menu.setAttribute('role', 'listbox');
  trigger.setAttribute('aria-controls', menu.id);
  wrapper.append(menu);
  const labels = [...select.labels].map((label) => [...label.childNodes]
    .filter((node) => node !== select && node !== wrapper)
    .map((node) => node.textContent).join('').trim()).filter(Boolean).join(' ');
  trigger.setAttribute('aria-label', labels || select.getAttribute('aria-label') || select.name);
  if (select.getAttribute('aria-describedby')) trigger.setAttribute('aria-describedby', select.getAttribute('aria-describedby'));

  let active = select.selectedIndex;
  let search = '';
  let searchTimer;
  function sync() {
    text.textContent = select.selectedOptions[0]?.textContent || 'Pilih';
    trigger.disabled = select.disabled;
    trigger.setAttribute('aria-required', String(select.required));
    trigger.setAttribute('aria-invalid', select.getAttribute('aria-invalid') || 'false');
    wrapper.style.minWidth = select.classList.contains('store-input') ? '100%' : '';
  }
  function highlight() {
    [...menu.children].forEach((option, i) => {
      option.classList.toggle('highlighted', i === active);
      option.setAttribute('aria-selected', String(i === select.selectedIndex));
    });
    const current = menu.children[active];
    if (current) {
      trigger.setAttribute('aria-activedescendant', current.id);
      current.scrollIntoView({block: 'nearest'});
    }
  }
  function choose(i) {
    if (!select.options[i] || select.options[i].disabled) return;
    select.selectedIndex = i;
    select.dispatchEvent(new Event('input', {bubbles: true}));
    select.dispatchEvent(new Event('change', {bubbles: true}));
    sync();
    menu.hidePopover();
    trigger.focus();
  }
  function position() {
    const rect = trigger.getBoundingClientRect();
    const below = window.innerHeight - rect.bottom - 12;
    const above = rect.top - 12;
    const up = below < 180 && above > below;
    menu.style.width = Math.min(Math.max(rect.width, 180), window.innerWidth - 24) + 'px';
    menu.style.maxHeight = Math.max(60, Math.min(280, up ? above : below)) + 'px';
    menu.style.left = Math.max(12, Math.min(rect.left, window.innerWidth - parseFloat(menu.style.width) - 12)) + 'px';
    menu.style.top = up ? 'auto' : (rect.bottom + 6) + 'px';
    menu.style.bottom = up ? (window.innerHeight - rect.top + 6) + 'px' : 'auto';
  }
  function open() {
    sync();
    menu.replaceChildren();
    [...select.options].forEach((option, i) => {
      const row = document.createElement('div');
      row.id = menu.id + '-' + i;
      row.setAttribute('role', 'option');
      row.setAttribute('aria-disabled', String(option.disabled));
      row.textContent = option.textContent;
      row.addEventListener('mousedown', (event) => event.preventDefault());
      row.addEventListener('click', () => choose(i));
      menu.append(row);
    });
    active = select.selectedIndex;
    position();
    menu.showPopover();
    trigger.setAttribute('aria-expanded', 'true');
    highlight();
  }
  trigger.addEventListener('click', () => {
    if (menu.matches(':popover-open')) menu.hidePopover();
    else open();
  });
  menu.addEventListener('toggle', () => {
    trigger.setAttribute('aria-expanded', String(menu.matches(':popover-open')));
    if (!menu.matches(':popover-open')) trigger.removeAttribute('aria-activedescendant');
  });
  trigger.addEventListener('keydown', (event) => {
    const keys = ['ArrowDown', 'ArrowUp', 'Home', 'End', 'Enter', ' ', 'Escape', 'Tab'];
    if (!keys.includes(event.key) && (event.key.length !== 1 || event.ctrlKey || event.metaKey || event.altKey)) return;
    if (event.key === 'Tab' || event.key === 'Escape') {
      if (menu.matches(':popover-open')) menu.hidePopover();
      return;
    }
    event.preventDefault();
    if (!menu.matches(':popover-open')) { open(); if (event.key === 'Enter' || event.key === ' ') return; }
    const enabled = [...select.options].map((option, i) => option.disabled ? -1 : i).filter((i) => i >= 0);
    if (event.key === 'Enter' || event.key === ' ') { choose(active); return; }
    if (event.key === 'Home') active = enabled[0];
    else if (event.key === 'End') active = enabled.at(-1);
    else if (event.key === 'ArrowDown') active = enabled[(enabled.indexOf(active) + 1) % enabled.length];
    else if (event.key === 'ArrowUp') active = enabled[(enabled.indexOf(active) - 1 + enabled.length) % enabled.length];
    else {
      search += event.key.toLocaleLowerCase();
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => { search = ''; }, 700);
      const match = enabled.find((i) => select.options[i].textContent.trim().toLocaleLowerCase().startsWith(search));
      if (match !== undefined) active = match;
    }
    highlight();
  });
  select.addEventListener('change', sync);
  select.addEventListener('invalid', (event) => {
    event.preventDefault();
    trigger.setAttribute('aria-invalid', 'true');
    trigger.focus();
  });
  select.form?.addEventListener('reset', () => queueMicrotask(sync));
  select.labels.forEach((label) => {
    if (label.htmlFor) label.addEventListener('click', (event) => {
      if (event.target === label) { event.preventDefault(); trigger.focus(); }
    });
  });
  new MutationObserver(sync).observe(select, {attributes: true, childList: true, subtree: true});
  window.addEventListener('resize', () => { if (menu.matches(':popover-open')) position(); });
  document.addEventListener('scroll', () => { if (menu.matches(':popover-open')) position(); }, true);
  sync();
});
const cancellationDialog = document.querySelector('#cancellation-dialog');
if (cancellationDialog) {
  const cancellationForm = cancellationDialog.querySelector('[data-cancellation-form]');
  const reasonInput = cancellationForm.elements.namedItem('reason');
  const confirmButton = cancellationForm.querySelector('[type="submit"]');
  let sourceButton;
  document.querySelectorAll('[data-cancel-parking]').forEach((form) => {
    form.addEventListener('submit', (event) => {
      event.preventDefault();
      sourceButton = event.submitter || form.querySelector('button');
      cancellationForm.reset();
      reasonInput.setCustomValidity('');
      cancellationForm.action = form.action;
      cancellationDialog.querySelector('[data-cancellation-receipt]').textContent = form.dataset.receipt;
      confirmButton.disabled = false;
      confirmButton.textContent = 'Batalkan transaksi';
      cancellationDialog.showModal();
    });
  });
  cancellationDialog.querySelectorAll('[data-close-cancellation]').forEach((button) => {
    button.addEventListener('click', () => cancellationDialog.close());
  });
  cancellationDialog.addEventListener('close', () => sourceButton?.focus());
  reasonInput.addEventListener('input', () => reasonInput.setCustomValidity(''));
  cancellationForm.addEventListener('submit', (event) => {
    reasonInput.value = reasonInput.value.trim();
    if (!reasonInput.value) {
      event.preventDefault();
      reasonInput.setCustomValidity('Alasan pembatalan wajib diisi.');
      reasonInput.reportValidity();
      return;
    }
    confirmButton.disabled = true;
    confirmButton.textContent = 'Membatalkan...';
  });
}const historyReceiptDialog = document.querySelector('#history-receipt-dialog');
if (historyReceiptDialog) {
  const receiptContent = historyReceiptDialog.querySelector('[data-history-receipt-content]');
  const printButton = historyReceiptDialog.querySelector('[data-print-history-receipt]');
  let receiptRequest;
  let receiptSource;
  document.querySelectorAll('[data-receipt-preview]').forEach((link) => {
    link.addEventListener('click', async (event) => {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      receiptRequest?.abort();
      const request = new AbortController();
      receiptRequest = request;
      receiptSource = link;
      receiptContent.textContent = 'Memuat struk...';
      printButton.disabled = true;
      historyReceiptDialog.showModal();
      try {
        const url = new URL(link.href);
        url.searchParams.set('preview', '1');
        const result = await fetch(url, {signal: request.signal});
        if (!result.ok || result.redirected) throw new Error('Struk belum dapat dimuat. Tutup modal lalu coba kembali.');
        const markup = await result.text();
        if (request.signal.aborted) return;
        const documentContent = new DOMParser().parseFromString(markup, 'text/html');
        const paper = documentContent.querySelector('.parking-receipt');
        if (!paper) throw new Error('Struk belum dapat dimuat. Tutup modal lalu coba kembali.');
        receiptContent.replaceChildren(paper);
        printButton.disabled = false;
        printButton.focus();
      } catch (error) {
        if (error.name !== 'AbortError') receiptContent.textContent = 'Struk belum dapat dimuat. Tutup modal lalu coba kembali.';
      }
    });
  });
  historyReceiptDialog.querySelectorAll('[data-close-history-receipt]').forEach((button) => {
    button.addEventListener('click', () => historyReceiptDialog.close());
  });
  historyReceiptDialog.addEventListener('close', () => {
    receiptRequest?.abort();
    document.body.classList.remove('history-receipt-print');
    receiptSource?.focus({preventScroll: true});
  });
  function printHistoryReceipt() {
    if (printButton.disabled) return;
    document.body.classList.add('history-receipt-print');
    window.print();
  }
  printButton.addEventListener('click', printHistoryReceipt);
  historyReceiptDialog.addEventListener('keydown', (event) => {
    if (event.key === 'F8') { event.preventDefault(); printHistoryReceipt(); }
  });
  window.addEventListener('afterprint', () => document.body.classList.remove('history-receipt-print'));
}
const activityDialog = document.querySelector('#activity-dialog');
if (activityDialog) {
  const container = activityDialog.querySelector('[data-activity-container]');
  let controller;
  let source;
  document.querySelectorAll('[data-open-activity]').forEach((link) => {
    link.addEventListener('click', async (event) => {
      event.preventDefault();
      controller?.abort();
      const request = new AbortController();
      controller = request;
      source = link;
      container.textContent = 'Memuat aktivitas...';
      activityDialog.showModal();
      try {
        const result = await fetch(link.href, {signal: request.signal});
        if (!result.ok || result.redirected) throw new Error('Activity unavailable');
        const markup = await result.text();
        if (request.signal.aborted) return;
        const detail = new DOMParser().parseFromString(markup, 'text/html').querySelector('[data-activity-detail]');
        if (!detail) throw new Error('Activity unavailable');
        container.replaceChildren(detail);
      } catch (error) {
        if (error.name !== 'AbortError') container.textContent = 'Aktivitas belum dapat dimuat. Tutup modal lalu coba kembali.';
      }
    });
  });
  activityDialog.querySelectorAll('[data-close-activity]').forEach((button) => {
    button.addEventListener('click', () => activityDialog.close());
  });
  activityDialog.addEventListener('close', () => {
    controller?.abort();
    source?.focus({preventScroll: true});
  });
}
document.querySelectorAll('[data-shift-money]').forEach((input) => {
  input.addEventListener('input', () => {
    const position = input.selectionStart ?? input.value.length;
    const before = input.value.slice(0, position).replace(/[^0-9]/g, '').length;
    const digits = input.value.replace(/[^0-9]/g, '').replace(/^0+(?=[0-9])/, '');
    input.value = digits.replace(/([0-9])(?=([0-9]{3})+$)/g, '$1.');
    let caret = 0;
    let count = 0;
    while (caret < input.value.length && count < before) {
      if (/[0-9]/.test(input.value[caret])) count++;
      caret++;
    }
    input.setSelectionRange(caret, caret);
  });
});
const openShiftModal = document.querySelector('#open-shift-modal');
document.querySelector('[data-open-shift-modal]')?.addEventListener('click', () => openShiftModal.showModal());
openShiftModal?.querySelectorAll('[data-close-shift-modal]').forEach((button) => button.addEventListener('click', () => openShiftModal.close()));
document.querySelectorAll('[data-close-shift]').forEach((form) => {
  const counted = form.elements.namedItem('counted_cash');
  const note = form.elements.namedItem('note');
  const output = form.querySelector('[data-shift-difference]');
  function updateDifference() {
    const value = BigInt(counted.value.replaceAll('.', '') || '0');
    const difference = value - BigInt(form.dataset.expected);
    output.textContent = counted.value === '' ? 'Isi hasil hitung uang' : 'Rp ' + new Intl.NumberFormat('id-ID').format(difference);
    output.className = counted.value === '' ? '' : difference < 0n ? 'shift-short' : difference > 0n ? 'shift-over' : 'shift-balanced';
    note.required = counted.value !== '' && difference !== 0n;
  }
  counted.addEventListener('input', updateDifference);
  updateDifference();
});
document.querySelectorAll('[data-shift-form]').forEach((form) => {
  form.addEventListener('submit', (event) => {
    const note = form.elements.namedItem('note');
    if (note?.required && !note.value.trim()) {
      event.preventDefault();
      note.setCustomValidity('Catatan selisih wajib diisi.');
      note.reportValidity();
      return;
    }
    const button = form.querySelector('[type="submit"]');
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
  });
  form.elements.namedItem('note')?.addEventListener('input', (event) => event.target.setCustomValidity(''));
  window.addEventListener('pageshow', () => {
    const button = form.querySelector('[type="submit"]');
    button.disabled = false;
    button.removeAttribute('aria-busy');
  });
});

const refundDialog = document.querySelector('#refund-dialog');
if (refundDialog) {
  const container = refundDialog.querySelector('[data-refund-content]');
  let controller;
  let source;
  document.querySelectorAll('[data-open-refund]').forEach((link) => {
    link.addEventListener('click', async (event) => {
      event.preventDefault();
      controller?.abort();
      const request = new AbortController();
      controller = request;
      source = link;
      container.textContent = 'Memuat pengembalian...';
      refundDialog.showModal();
      try {
        const result = await fetch(link.href, {signal: request.signal});
        if (!result.ok || result.redirected) throw new Error('Refund unavailable');
        const markup = await result.text();
        if (request.signal.aborted) return;
        const detail = new DOMParser().parseFromString(markup, 'text/html').querySelector('[data-refund-detail]');
        if (!detail) throw new Error('Refund unavailable');
        container.replaceChildren(detail);
        const form = detail.querySelector('[data-refund-form]');
        if (form) {
          form.elements.namedItem('return_to').value = window.location.pathname + window.location.search;
          form.addEventListener('submit', () => {
            const button = form.querySelector('[type="submit"]');
            button.disabled = true;
            button.setAttribute('aria-busy', 'true');
          });
        }
      } catch (error) {
        if (error.name !== 'AbortError') container.textContent = 'Data pengembalian belum dapat dimuat. Tutup modal lalu coba kembali.';
      }
    });
  });
  refundDialog.addEventListener('click', (event) => {
    if (event.target.closest('[data-close-refund]')) refundDialog.close();
  });
  refundDialog.addEventListener('close', () => {
    controller?.abort();
    source?.focus({preventScroll: true});
  });
}

// Escape returns to POS from pages with a back link after open overlays are closed.
const backToPOS = document.querySelector('[data-back-to-pos]');
if (backToPOS) {
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing || event.repeat) return;
    if (document.querySelector('dialog[open], details[open]') ||
        document.body.classList.contains('sidebar-open') || window.Swal?.isVisible()) return;
    event.preventDefault();
    window.location.assign(backToPOS.href);
  }, { capture: true });
}

const posViewAll = document.querySelector('[data-pos-view-all]');
if (posViewAll) {
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'F9' || event.defaultPrevented || event.isComposing || event.repeat ||
        event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
    if (document.querySelector('dialog[open]') ||
        document.body.classList.contains('sidebar-open') || window.Swal?.isVisible()) return;
    event.preventDefault();
    window.location.assign(posViewAll.href);
  });
}


// Keep unused function keys from opening browser actions in the cashier workspace.
if (document.body.classList.contains('cashier-app')) {
  document.addEventListener('keydown', (event) => {
    if (event.key === 'F11') return; // Preserve the browser's fullscreen shortcut on every page.
    if (!/^F([1-9]|1[0-2])$/.test(event.key) || event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
    const paymentShortcut = (event.key === 'F1' || event.key === 'F2' || event.key === 'F3' || event.key === 'F4') && document.querySelector('[data-parking-payment]');
    const historyShortcut = event.key === 'F9' && document.querySelector('[data-pos-view-all]');

    const printShortcut = event.key === 'F8' && document.querySelector('[data-print-receipt], #history-receipt-dialog[open] [data-print-history-receipt]');
    const shiftDetailShortcut = event.key === 'F5' && document.querySelector('[data-pos-shift-detail]');
    const shiftHistoryShortcut = event.key === 'F6' && document.querySelector('[data-shift-history-shortcut]');
    if (paymentShortcut || historyShortcut || printShortcut || shiftDetailShortcut || shiftHistoryShortcut) return;
    event.preventDefault();
  }, { capture: true });
}

const posShiftDetail = document.querySelector('[data-pos-shift-detail]');
if (posShiftDetail) {
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'F5' || event.isComposing || event.repeat ||
        event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
    if (event.defaultPrevented) return;
    event.preventDefault();
    if (document.querySelector('dialog[open], details[open]') ||
        document.body.classList.contains('sidebar-open') || window.Swal?.isVisible()) return;
    window.location.assign(posShiftDetail.href);
  });
}

const shiftHistoryShortcut = document.querySelector('[data-shift-history-shortcut]');
if (shiftHistoryShortcut) {
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'F6' || event.defaultPrevented || event.isComposing || event.repeat ||
        event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
    event.preventDefault();
    if (document.querySelector('dialog[open], details[open]') ||
        document.body.classList.contains('sidebar-open') || window.Swal?.isVisible()) return;
    window.location.assign(shiftHistoryShortcut.href);
  });
}

const shiftSelectionForm = document.querySelector('[data-confirm-shift-selection]');
if (shiftSelectionForm) {
  let choosingShift = false;
  shiftSelectionForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (choosingShift) return;
    const button = event.submitter;
    if (!button || !['pagi', 'siang'].includes(button.value)) return;
    choosingShift = true;
    const label = button.value === 'pagi' ? 'Shift Pagi' : 'Shift Siang';
    let submitted = false;
    try {
      const accepted = window.Swal
        ? (await Swal.fire({
            title: 'Konfirmasi pilihan shift',
            text: 'Apakah Anda benar memilih ' + label + '? Periksa kembali sebelum masuk POS.',
            icon: 'question', showCancelButton: true,
            confirmButtonText: 'Ya, pilih ' + label, cancelButtonText: 'Pilih ulang',
            confirmButtonColor: orange, cancelButtonColor: '#64748b',
            reverseButtons: true, focusCancel: true,
          })).isConfirmed
        : window.confirm('Apakah Anda benar memilih ' + label + '?');
      if (!accepted) return;
      const period = document.createElement('input');
      period.type = 'hidden'; period.name = 'period'; period.value = button.value;
      period.dataset.confirmedShiftPeriod = '';
      shiftSelectionForm.append(period);
      shiftSelectionForm.querySelectorAll('button[type="submit"]').forEach((item) => { item.disabled = true; });
      button.setAttribute('aria-busy', 'true');
      submitted = true;
      shiftSelectionForm.submit();
    } finally {
      if (!submitted) { choosingShift = false; button.focus(); }
    }
  });
  window.addEventListener('pageshow', () => {
    choosingShift = false;
    shiftSelectionForm.querySelectorAll('[data-confirmed-shift-period]').forEach((input) => input.remove());
    shiftSelectionForm.querySelectorAll('button[type="submit"]').forEach((button) => { button.disabled = false; button.removeAttribute('aria-busy'); });
  });
}

