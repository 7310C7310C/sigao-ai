(function () {
  'use strict';
  var KEYS = ['sigao.theme', 'sigao.fontSize', 'sigao.lineHeight', 'sigao.verseSpacing', 'sigao.columns', 'sigao.script', 'sigao.progress.v2', 'sigao.history.v2', 'sigao.bookmarks.v1', 'sigao.searchFilters'];

  var PANEL_CSS = '.settings-offline-link{width:100%;text-decoration:none;}.settings-panel{position:absolute;top:calc(100% + 6px);right:.4rem;z-index:70;width:min(19rem,calc(100vw - 1.25rem));max-height:calc(100vh - 5rem);overflow-y:auto;padding:.9rem;background:var(--card);border:1px solid var(--line);border-radius:14px;box-shadow:var(--shadow-lg);opacity:0;transform:translateY(-6px);pointer-events:none;transition:opacity .16s ease,transform .16s ease;}.settings-panel.is-open{opacity:1;transform:none;pointer-events:auto;}.setting-group + .setting-group{margin-top:.8rem;}.setting-label{margin:0 0 .35rem;font-size:.78rem;font-weight:700;letter-spacing:.06em;color:var(--muted);}.segmented{display:flex;gap:.35rem;}.segmented button{flex:1;min-height:44px;padding:.25rem .4rem;border:1px solid var(--line);border-radius:9px;background:var(--paper);color:var(--ink);font:inherit;font-size:.84rem;cursor:pointer;transition:background-color .16s ease,border-color .16s ease,color .16s ease,transform .16s ease;}.segmented button:active{transform:translateY(1px);}.segmented button:hover{border-color:var(--accent-text);color:var(--accent-text);}.segmented button.is-active{background:var(--accent);border-color:var(--accent);color:var(--accent-contrast);font-weight:700;}@media print{.site-header,.back-to-top,.skip-link,.settings-panel,.chapter-nav,.chapter-share,.ai-actions,.ai-panel,.breadcrumb,.chapter-back,.noscript-note,.offline-book,.download-progress,.verse-mark-popover{display:none !important;}body{background:#fff;color:#000;display:block;}.container{max-width:none;padding:0;}.chapter-page{max-width:none;}a{color:#000;text-decoration:none;}.verse{break-inside:avoid;}.verse .vt{font-size:12pt;}}';
  function injectPanelCSS() {
    if (document.getElementById('sigao-panel-css')) return;
    var st = document.createElement('style');
    st.id = 'sigao-panel-css';
    st.textContent = PANEL_CSS;
    document.head.appendChild(st);
  }

  function injectSettings() {
    var panel = document.getElementById('settings-panel');
    if (!panel || panel.querySelector('[data-action="line-height"]')) return;
    var html = '<div class="setting-group"><p class="setting-label">行距</p><div class="segmented">' +
      '<button data-action="line-height" data-value="compact">紧凑</button>' +
      '<button data-action="line-height" data-value="normal">标准</button>' +
      '<button data-action="line-height" data-value="loose">宽松</button></div></div>' +
      '<div class="setting-group"><p class="setting-label">段距</p><div class="segmented">' +
      '<button data-action="verse-spacing" data-value="small">小</button>' +
      '<button data-action="verse-spacing" data-value="normal">标准</button>' +
      '<button data-action="verse-spacing" data-value="large">大</button></div></div>' +
      '<div class="setting-group"><p class="setting-label">分栏</p><div class="segmented">' +
      '<button data-action="columns" data-value="single">单栏</button>' +
      '<button data-action="columns" data-value="two">双栏</button></div></div>' +
      '<div class="setting-group"><p class="setting-label">字形</p><div class="segmented">' +
      '<button data-action="script" data-value="simplified">简体</button>' +
      '<button data-action="script" data-value="traditional">繁體</button></div></div>' +
      '<div class="setting-group"><p class="setting-label">数据</p><div class="segmented">' +
      '<button type="button" id="export-data">导出备份</button>' +
      '<button type="button" id="import-data">导入备份</button>' +
      '<input type="file" id="import-data-file" accept="application/json,.json" hidden></div></div>';
    var wrap = document.createElement('div');
    wrap.innerHTML = html;
    var offline = panel.querySelector('.setting-group:last-child');
    while (wrap.firstChild) panel.insertBefore(wrap.firstChild, offline);
    var install = document.createElement('button');
    install.type = 'button'; install.id = 'pwa-install'; install.className = 'btn btn-ghost settings-offline-link';
    install.hidden = true; install.style.marginTop = '.45rem'; install.textContent = '安装到桌面';
    if (offline) offline.appendChild(install);
  }

  function showUpdateToast() {
    if (document.getElementById('sigao-update-toast')) return;
    var b = document.createElement('button');
    b.type = 'button'; b.id = 'sigao-update-toast'; b.className = 'btn btn-primary';
    b.textContent = '发现新版本，点击刷新';
    b.style.cssText = 'position:fixed;left:50%;bottom:calc(1rem + env(safe-area-inset-bottom));transform:translateX(-50%);z-index:120;box-shadow:var(--shadow-lg);';
    b.addEventListener('click', function () { window.location.reload(); });
    if (document.body) document.body.appendChild(b);
  }

  function initPWA() {
    var installBtn = document.getElementById('pwa-install');
    var deferred = null;
    window.addEventListener('beforeinstallprompt', function (e) {
      e.preventDefault(); deferred = e;
      if (installBtn) installBtn.hidden = false;
    });
    window.addEventListener('appinstalled', function () {
      deferred = null; if (installBtn) installBtn.hidden = true;
    });
    if (installBtn) installBtn.addEventListener('click', function () {
      if (!deferred) { installBtn.hidden = true; return; }
      try { deferred.prompt(); } catch (e) {}
      if (deferred.userChoice && typeof deferred.userChoice.then === 'function') {
        deferred.userChoice.then(done, done);
      } else { done(); }
      function done() { deferred = null; installBtn.hidden = true; }
    });
  }

  function initServiceWorker() {
    if (!('serviceWorker' in navigator)) return;
    var hadController = !!navigator.serviceWorker.controller;
    var notified = false, checking = false;
    function maybeNotify() {
      if (notified || checking) return;
      var meta = document.querySelector('meta[name="sw-version"]');
      var pageVersion = meta ? meta.getAttribute('content') || '' : '';
      if (!pageVersion || !window.fetch) return;
      checking = true;
      fetch(location.href, { credentials: 'same-origin', cache: 'no-store' }).then(function (r) {
        return r && r.ok ? r.text() : '';
      }).then(function (html) {
        var m = /<meta name="sw-version" content="([^"]+)"/.exec(html || '');
        if (m && m[1] && m[1] !== pageVersion && !notified) {
          notified = true;
          hadController = true;
          if (window.SigaoExtras && typeof window.SigaoExtras.showUpdateToast === 'function') window.SigaoExtras.showUpdateToast();
        }
      }).catch(function () {}).then(function () { checking = false; });
    }
    navigator.serviceWorker.addEventListener('controllerchange', function () {
      if (!hadController) return;
      if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', maybeNotify, { once: true });
      else maybeNotify();
    });
    window.addEventListener('load', function () {
      navigator.serviceWorker.register('/sw.js', { updateViaCache: 'none' }).catch(function () {});
    });
  }

  function initDataTransfer() {
    var exp = document.getElementById('export-data');
    var imp = document.getElementById('import-data');
    var file = document.getElementById('import-data-file');
    if (exp) exp.addEventListener('click', function () {
      var out = { app: 'sigao', version: 1, exportedAt: new Date().toISOString(), keys: {} };
      var store = null;
      try { store = window.localStorage; } catch (e) {}
      KEYS.forEach(function (k) { try { var v = store && store.getItem(k); if (v !== null) out.keys[k] = v; } catch (e) {} });
      try {
        var blob = new Blob([JSON.stringify(out, null, 2)], { type: 'application/json' });
        var url = URL.createObjectURL(blob);
        var a = document.createElement('a');
        var d = new Date(); var pad = function (n) { return n < 10 ? '0' + n : '' + n; };
        a.href = url; a.download = 'sigao-backup-' + d.getFullYear() + pad(d.getMonth() + 1) + pad(d.getDate()) + '.json';
        document.body.appendChild(a); a.click(); a.remove();
        setTimeout(function () { try { URL.revokeObjectURL(url); } catch (e) {} }, 1000);
      } catch (e) {}
    });
    if (imp && file) {
      imp.addEventListener('click', function () { file.click(); });
      file.addEventListener('change', function () {
        var f = file.files && file.files[0]; if (!f) return;
        var reader = new FileReader();
        reader.onload = function () {
          try {
            var data = JSON.parse(String(reader.result || ''));
            if (!data || data.app !== 'sigao' || !data.keys || typeof data.keys !== 'object') throw new Error('shape');
            if (typeof window.confirm === 'function' && !window.confirm('导入会覆盖当前阅读进度、收藏与阅读设置，继续？')) { file.value = ''; return; }
            KEYS.forEach(function (k) {
              if (typeof data.keys[k] === 'string') { try { window.localStorage.setItem(k, data.keys[k]); } catch (e) {} }
            });
            window.location.reload();
          } catch (e) { if (typeof window.alert === 'function') window.alert('备份文件格式不正确。'); }
          file.value = '';
        };
        reader.readAsText(f);
      });
    }
  }

  function initScriptConverter() {
    var root = document.documentElement;
    if (root.dataset.script !== 'traditional' || window.SigaoZhConvert) return;
    var meta = document.querySelector('meta[name="sw-version"]');
    var version = meta ? meta.getAttribute('content') || '' : '';
    var s = document.createElement('script');
    s.src = '/assets/zh-convert.js?v=' + encodeURIComponent(version);
    s.defer = true;
    s.onerror = function () { root.setAttribute('data-script-ready', '1'); };
    document.head.appendChild(s);
    setTimeout(function () { if (root.dataset.script === 'traditional') root.setAttribute('data-script-ready', '1'); }, 5000);
  }

  window.SigaoExtras = { showUpdateToast: showUpdateToast };
  var convertStarted = false;
  function startConverter() {
    if (convertStarted) return;
    convertStarted = true;
    initScriptConverter();
  }
  window.addEventListener('sigao:app-ready', startConverter);
  function init() {
    injectPanelCSS();
    injectSettings();
    initPWA();
    initServiceWorker();
    initDataTransfer();
    if (document.readyState === 'complete') startConverter();
    else document.addEventListener('DOMContentLoaded', startConverter, { once: true });
  }
  init();
})();
