(function () {
  'use strict';

  // Confirm dialogs for destructive/submitting forms via data-confirm,
  // and disable the submit button while the import form is submitting.
  document.addEventListener('submit', function (e) {
    var form = e.target;
    if (!form || form.tagName !== 'FORM') return;

    var msg = form.getAttribute('data-confirm');
    if (msg) {
      var ok = false;
      try { ok = window.confirm(msg); } catch (err) { ok = true; }
      if (!ok) {
        e.preventDefault();
        return;
      }
    }

    if (form.hasAttribute('data-submit-disable')) {
      var btn = form.querySelector('button[type="submit"], input[type="submit"]');
      if (btn) {
        var busyText = form.getAttribute('data-busy-text') || '处理中…';
        window.setTimeout(function () {
          btn.disabled = true;
          if (btn.tagName === 'BUTTON') btn.textContent = busyText;
          else btn.value = busyText;
        }, 0);
      }
    }
  });
})();
