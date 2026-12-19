(function () {
  'use strict';
  var OFFLINE_BOOKS_KEY = 'sigao.offline.books.v1';
  var OFFLINE_CACHE = 'sigao-offline-v1';
  var PAGES_CACHE = 'sigao-pages-v1';
  var SITE_META_CACHE = 'sigao-site-meta-v1';
  var SITE_ACTIVE_PATH = '/__sigao_offline_site_active__';
  var ASSETS_CACHE = 'sigao-assets-v1';

  function toArray(list) {
    return Array.prototype.slice.call(list || []);
  }
  function storageGet(key) {
    try { return window.localStorage.getItem(key); } catch (e) { return null; }
  }
  function storageSet(key, value) {
    try { window.localStorage.setItem(key, value); return true; } catch (e) { return false; }
  }
  function readJSON(key, fallback) {
    var raw = storageGet(key);
    if (!raw) return fallback;
    try {
      var value = JSON.parse(raw);
      return value == null ? fallback : value;
    } catch (e) {
      return fallback;
    }
  }
  function writeJSON(key, value) {
    storageSet(key, JSON.stringify(value));
  }

  /* ---------- Offline book download ---------- */
  function initOfflineBook() {
    var page = document.querySelector('.book-page[data-book-slug]');
    var section = document.getElementById('offline-book');
    if (!page || !section) return;
    var statusEl = document.getElementById('offline-status');
    var progressEl = document.getElementById('offline-progress');
    var progressBar = document.getElementById('offline-progress-bar');
    var downloadBtn = document.getElementById('offline-download');
    var removeBtn = document.getElementById('offline-remove');
    if (!statusEl || !downloadBtn || !removeBtn) return;
    function markUnavailable() {
      statusEl.textContent = '当前离线功能不可用：Service Worker 未启用或注册失败。';
      statusEl.classList.add('is-error');
      downloadBtn.disabled = true;
      removeBtn.hidden = true;
    }
    if (!('caches' in window) || !('serviceWorker' in navigator) || !navigator.serviceWorker.ready) {
      markUnavailable();
      return;
    }
    var slug = page.getAttribute('data-book-slug') || '';
    var bookName = page.getAttribute('data-book-name') || '';
    if (!slug || !bookName) return;
    var pageURL = location.origin + location.pathname;
    var pagePrefix = '/book/' + slug + '/';
    var seen = {};
    var chapterURLs = [];
    toArray(document.querySelectorAll('.chapter-grid a[href]')).forEach(function (a) {
      var href = '';
      try { href = new URL(a.getAttribute('href'), location.href).href.split('#')[0]; } catch (e) { href = (a.href || '').split('#')[0]; }
      if (!href || href === pageURL || seen[href]) return;
      try { if (new URL(href).pathname.indexOf(pagePrefix) !== 0) return; } catch (e2) { return; }
      seen[href] = true;
      chapterURLs.push(href);
    });
    if (!chapterURLs.length) return;
    var expectedPages = chapterURLs.length + 1;
    var state = 'idle';
    var progress = { phase: '', done: 0, total: 0 };
    var lastBundleReport = 0;
    var downloaded = false;
    var siteIncluded = false;
    var lastError = '';
    var refreshSeq = 0;

    function isOnline() {
      return navigator.onLine !== false;
    }
    function currentVersion() {
      var contentVersion = page.getAttribute('data-offline-version') || '';
      if (contentVersion) return contentVersion;
      var meta = document.querySelector('meta[name="sw-version"]');
      return meta ? meta.getAttribute('content') || '' : '';
    }
    function getBooks() {
      var books = readJSON(OFFLINE_BOOKS_KEY, {});
      return books && typeof books === 'object' ? books : {};
    }
    function siteIncludesBook() {
      return caches.open(SITE_META_CACHE).then(function (metaCache) {
        return metaCache.match(location.origin + SITE_ACTIVE_PATH);
      }).then(function (res) {
        if (!res) return null;
        return res.json().then(function (value) { return value; }, function () { return null; });
      }).then(function (pointer) {
        if (!pointer || typeof pointer !== 'object' || typeof pointer.cacheName !== 'string' || !pointer.pages) return false;
        return caches.open(pointer.cacheName).then(function (cache) {
          return Promise.all([
            cache.keys(),
            cache.match(pageURL, { ignoreSearch: true })
          ]).then(function (result) {
            return !!result[1] && result[0].length >= pointer.pages;
          });
        });
      }).catch(function () { return false; });
    }
    function setStatus(text, isError) {
      statusEl.textContent = text;
      statusEl.classList.toggle('is-error', !!isError);
    }
    function setProgress(percent) {
      if (!progressEl || !progressBar) return;
      progressEl.hidden = false;
      if (percent === null || typeof percent !== 'number' || !isFinite(percent)) {
        progressEl.setAttribute('data-indeterminate', 'true');
        progressEl.removeAttribute('aria-valuenow');
        progressBar.style.width = '35%';
        return;
      }
      var pct = Math.max(0, Math.min(100, Math.round(percent)));
      progressEl.removeAttribute('data-indeterminate');
      progressEl.setAttribute('aria-valuenow', String(pct));
      progressBar.style.width = pct + '%';
    }
    function hideProgress() {
      if (!progressEl) return;
      progressEl.hidden = true;
      progressEl.removeAttribute('data-indeterminate');
      progressEl.setAttribute('aria-valuenow', '0');
      if (progressBar) progressBar.style.width = '0%';
    }
    function render() {
      section.hidden = false;
      var online = isOnline();
      if (state !== 'downloading') hideProgress();
      if (state === 'downloading') {
        var pct = null;
        var text = '正在准备下载本卷离线包…';
        if (progress.phase === 'bundle') {
          if (progress.total > 0) {
            pct = progress.done * 100 / progress.total;
            text = '正在下载本卷离线包 ' + Math.min(100, Math.floor(pct)) + '%…';
          } else {
            text = '正在下载本卷离线包…';
          }
        } else if (progress.phase === 'unpack') {
          if (progress.total > 0) pct = progress.done * 100 / progress.total;
          text = '正在解压本卷离线包 ' + progress.done + ' / ' + progress.total + ' 页…';
        } else if (progress.phase === 'assets') {
          text = '正在缓存离线页面资源…';
        } else if (progress.phase === 'fallback') {
          if (progress.total > 0) pct = progress.done * 100 / progress.total;
          text = '正在下载本卷离线包 ' + progress.done + ' / ' + progress.total + ' 章…';
        }
        setStatus(text, false);
        setProgress(pct);
        downloadBtn.hidden = false;
        downloadBtn.textContent = '下载中…';
        downloadBtn.disabled = true;
        removeBtn.hidden = true;
        return;
      }
      if (state === 'removing') {
        setStatus('正在删除离线内容…', false);
        downloadBtn.hidden = true;
        removeBtn.hidden = true;
        return;
      }
      if (downloaded) {
        var meta = getBooks()[slug];
        var version = currentVersion();
        var mismatch = !!(version && meta && typeof meta === 'object' && meta.versionScheme === 'book-content-v1' && meta.version && meta.version !== version);
        var text = '已离线 · ' + chapterURLs.length + ' 章';
        if (mismatch) text += ' · 有新版本可更新';
        if (lastError) text = lastError + ' ' + text;
        setStatus(text, !!lastError);
        downloadBtn.hidden = !mismatch;
        downloadBtn.textContent = '更新离线';
        downloadBtn.disabled = !online;
        removeBtn.hidden = false;
        removeBtn.disabled = false;
        return;
      }
      if (siteIncluded) {
        setStatus('已包含在全站离线包中 · 可离线阅读', false);
        downloadBtn.hidden = true;
        removeBtn.hidden = true;
        return;
      }
      if (!online) {
        setStatus('当前离线，联网后可下载本卷。', false);
        downloadBtn.hidden = false;
        downloadBtn.textContent = '离线下载本卷';
        downloadBtn.disabled = true;
        removeBtn.hidden = true;
        return;
      }
      setStatus(lastError || '下载本卷后，无网络也能阅读。', !!lastError);
      downloadBtn.hidden = false;
      downloadBtn.textContent = lastError ? '重试下载' : '离线下载本卷';
      downloadBtn.disabled = false;
      removeBtn.hidden = true;
    }
    function countBookPages(cache) {
      return cache.keys().then(function (keys) {
        var count = 0;
        keys.forEach(function (req) {
          try {
            if (new URL(req.url).pathname.indexOf(pagePrefix) === 0) count += 1;
          } catch (e) {}
        });
        return count;
      });
    }
    function clearBookPagesFrom(cacheName) {
      return caches.open(cacheName).then(function (cache) {
        return cache.keys().then(function (keys) {
          var jobs = [];
          keys.forEach(function (req) {
            try {
              if (new URL(req.url).pathname.indexOf(pagePrefix) === 0) jobs.push(cache.delete(req));
            } catch (e) {}
          });
          return Promise.all(jobs);
        });
      });
    }
    function clearBookPages() {
      return clearBookPagesFrom(OFFLINE_CACHE);
    }
    function refresh() {
      if (state !== 'idle') return Promise.resolve();
      var seq = ++refreshSeq;
      return Promise.all([
        caches.open(OFFLINE_CACHE).then(countBookPages),
        siteIncludesBook()
      ]).then(function (result) {
        if (seq !== refreshSeq || state !== 'idle') return;
        var count = result[0];
        siteIncluded = result[1];
        var books = getBooks();
        if (count >= expectedPages) {
          var meta = books[slug];
          if (!meta || typeof meta !== 'object') {
            books[slug] = {
              name: bookName,
              chapters: chapterURLs.length,
              version: currentVersion(),
              versionScheme: 'book-content-v1',
              updatedAt: 0
            };
            writeJSON(OFFLINE_BOOKS_KEY, books);
          } else if (meta.versionScheme !== 'book-content-v1') {
            // Legacy metadata stored the global asset version. Upgrade it to
            // the book-content fingerprint silently once so UI-only releases
            // never produce a false "new version" notice.
            meta.version = currentVersion();
            meta.versionScheme = 'book-content-v1';
            books[slug] = meta;
            writeJSON(OFFLINE_BOOKS_KEY, books);
          }
          downloaded = true;
          render();
          return;
        }
        downloaded = false;
        if (books[slug]) {
          delete books[slug];
          writeJSON(OFFLINE_BOOKS_KEY, books);
        }
        if (count > 0) {
          return clearBookPages().then(function () {
            if (seq === refreshSeq && state === 'idle') render();
          });
        }
        render();
      }).catch(function () {
        if (seq === refreshSeq) render();
      });
    }
    function runPool(items, limit, worker) {
      var next = 0;
      var failure = null;
      var runners = [];
      function run() {
        if (failure || next >= items.length) return Promise.resolve();
        var idx = next++;
        return Promise.resolve().then(function () {
          return worker(items[idx], idx);
        }).then(run, function (err) {
          if (!failure) failure = err;
        });
      }
      var count = Math.min(limit, items.length);
      for (var i = 0; i < count; i++) runners.push(run());
      return Promise.all(runners).then(function () {
        if (failure) throw failure;
      });
    }
    function cacheShellAndAssets() {
      var assets = [];
      var seenAssets = {};
      function addAsset(href) {
        if (!href) return;
        try {
          var u = new URL(href, location.href);
          if (u.origin === location.origin && u.pathname.indexOf('/assets/') === 0 && !seenAssets[u.href]) {
            seenAssets[u.href] = true;
            assets.push(u.href);
          }
        } catch (e) {}
      }
      function ignore() {}
      toArray(document.querySelectorAll('script[src]')).forEach(function (el) {
        addAsset(el.getAttribute('src'));
      });
      toArray(document.querySelectorAll('link[href]')).forEach(function (el) {
        var rel = (el.getAttribute('rel') || '').toLowerCase();
        if (rel === 'manifest' || rel === 'icon' || rel === 'apple-touch-icon') addAsset(el.getAttribute('href'));
      });
      addAsset(section.getAttribute('data-offline-site-script'));
      var svMeta = document.querySelector('meta[name="sw-version"]');
      if (svMeta) {
        var sv = encodeURIComponent(svMeta.getAttribute('content') || '');
        addAsset('/assets/zh-convert.js?v=' + sv);
        addAsset('/assets/zh-s2t.json?v=' + sv);
      }
      return caches.open(OFFLINE_CACHE).then(function (cache) {
        return Promise.all(['/', '/bookmarks/', '/recent/', '/offline/'].map(function (path) {
          var url = location.origin + path;
          return fetch(url, { credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
            if (!res || !res.ok) return;
            return cache.put(url, res);
          }).catch(ignore);
        }));
      }).then(function () {
        return caches.open(ASSETS_CACHE);
      }).then(function (cache) {
        return Promise.all(assets.map(function (url) {
          return cache.match(url).then(function (hit) {
            if (hit) return;
            return fetch(url, { credentials: 'same-origin' }).then(function (res) {
              if (!res || !res.ok) return;
              return cache.put(url, res);
            });
          }).catch(ignore);
        }));
      });
    }
    function absURL(path) {
      try { return new URL(path, location.href).href; } catch (e) { return path; }
    }
    function fetchBundle(url, totalSize, onProgress) {
      return fetch(url, { credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
        if (!res || !res.ok) throw new Error('bundle');
        var expected = typeof totalSize === 'number' && totalSize > 0 ? totalSize : 0;
        if (!res.body || !res.body.getReader) {
          return res.arrayBuffer().then(function (buffer) {
            if (onProgress) onProgress(buffer.byteLength, expected);
            return buffer;
          });
        }
        var reader = res.body.getReader();
        var target = expected > 0 ? new Uint8Array(expected) : null;
        var chunks = [];
        var loaded = 0;
        function finish() {
          if (target && loaded === target.length) return target.buffer;
          var parts = chunks;
          if (target) {
            parts = [];
            if (loaded > 0) parts.push(target.subarray(0, Math.min(loaded, target.length)));
          }
          var total = 0;
          for (var i = 0; i < parts.length; i++) total += parts[i].length;
          var out = new Uint8Array(total);
          var off = 0;
          for (var j = 0; j < parts.length; j++) {
            out.set(parts[j], off);
            off += parts[j].length;
          }
          return out.buffer;
        }
        function pump() {
          return reader.read().then(function (step) {
            if (step.done) {
              if (onProgress) onProgress(loaded, expected);
              return finish();
            }
            var chunk = step.value;
            if (target && loaded + chunk.length <= target.length) {
              target.set(chunk, loaded);
            } else {
              if (target) {
                if (loaded > 0) chunks.push(target.subarray(0, Math.min(loaded, target.length)));
                target = null;
              }
              chunks.push(chunk);
            }
            loaded += chunk.length;
            if (onProgress) onProgress(loaded, expected);
            return pump();
          });
        }
        return pump();
      });
    }
    function fetchBookManifest() {
      var siteURL = section.getAttribute('data-offline-site-url') || '/offline/';
      return fetch(absURL(siteURL), { credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
        if (!res || !res.ok) throw new Error('site page');
        return res.text();
      }).then(function (html) {
        var m = /data-manifest-url="([^"]+)"/.exec(html || '');
        if (!m) throw new Error('manifest url');
        return fetch(absURL(m[1].replace(/&amp;/g, '&')), { credentials: 'same-origin', cache: 'no-store' });
      }).then(function (res) {
        if (!res || !res.ok) throw new Error('manifest');
        return res.json();
      });
    }
    function downloadBookBundle(bundle, csp) {
      progress = {
        phase: 'bundle',
        done: 0,
        total: (typeof bundle.size === 'number' && bundle.size > 0) ? bundle.size : 0
      };
      lastBundleReport = 0;
      render();
      return fetchBundle(absURL(bundle.url), progress.total, function (loaded, total) {
        progress.done = loaded;
        progress.total = total;
        var now = Date.now();
        if ((total > 0 && loaded >= total) || now - lastBundleReport >= 100) {
          lastBundleReport = now;
          if (state === 'downloading') render();
        }
      }).then(function (buffer) {
        if (!buffer || buffer.byteLength < 4) throw new Error('book bundle content');
        var view = new DataView(buffer);
        var headerLen = view.getUint32(0, false);
        if (headerLen <= 0 || 4 + headerLen > buffer.byteLength) throw new Error('book bundle header');
        var headerText = new TextDecoder('utf-8').decode(new Uint8Array(buffer, 4, headerLen));
        var entries = JSON.parse(headerText);
        if (!Array.isArray(entries) || !entries.length) throw new Error('book bundle entries');
        var bodyStart = 4 + headerLen;
        var entrySet = {};
        for (var i = 0; i < entries.length; i++) {
          var entry = entries[i];
          if (!entry || typeof entry.p !== 'string' || typeof entry.o !== 'number' ||
              typeof entry.l !== 'number' || entry.o < 0 || entry.l <= 0 ||
              bodyStart + entry.o + entry.l > buffer.byteLength) {
            throw new Error('book bundle entry');
          }
          entrySet[entry.p] = true;
        }
        var required = [new URL(pageURL).pathname];
        for (var ci = 0; ci < chapterURLs.length; ci++) required.push(new URL(chapterURLs[ci]).pathname);
        for (var ri = 0; ri < required.length; ri++) {
          if (!entrySet[required[ri]]) throw new Error('book bundle incomplete');
        }
        var headers = { 'Content-Type': 'text/html; charset=utf-8' };
        if (csp) headers['Content-Security-Policy'] = csp;
        progress = { phase: 'unpack', done: 0, total: entries.length };
        render();
        return caches.open(OFFLINE_CACHE).then(function (cache) {
          return runPool(entries, 8, function (entry) {
            var pageBytes = new Uint8Array(buffer, bodyStart + entry.o, entry.l);
            var response = new Response(new Blob([pageBytes], { type: 'text/html; charset=utf-8' }), {
              status: 200,
              headers: headers
            });
            return cache.put(absURL(entry.p), response).then(function () {
              progress.done += 1;
              if (progress.done === progress.total || progress.done % 4 === 0) render();
            });
          });
        });
      });
    }
    function downloadBookPagesFallback() {
      var urls = [pageURL].concat(chapterURLs);
      progress = { phase: 'fallback', done: 0, total: chapterURLs.length };
      render();
      return caches.open(OFFLINE_CACHE).then(function (cache) {
        return runPool(urls, 4, function (url) {
          return fetch(url, { credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
            if (!res || !res.ok) throw new Error('bad status');
            var type = res.headers.get('content-type') || '';
            if (type.indexOf('text/html') === -1) throw new Error('bad content type');
            return cache.put(url, res).then(function () {
              if (url !== pageURL) {
                progress.done += 1;
                render();
              }
            });
          });
        });
      });
    }
    function downloadBook() {
      if (state !== 'idle' || !isOnline()) return;
      var wasDownloaded = downloaded;
      state = 'downloading';
      progress = { phase: 'prepare', done: 0, total: 0 };
      lastError = '';
      render();
      fetchBookManifest().catch(function () { return null; }).then(function (manifest) {
        var bundle = manifest && manifest.bookBundles && manifest.bookBundles[slug];
        if (bundle && typeof bundle === 'object' && typeof bundle.url === 'string' && bundle.url) {
          return downloadBookBundle(bundle, (manifest && typeof manifest.csp === 'string') ? manifest.csp : '');
        }
        return downloadBookPagesFallback();
      }).then(function () {
        progress = { phase: 'assets', done: 0, total: 0 };
        render();
        return cacheShellAndAssets();
      }).then(function () {
        var books = getBooks();
        books[slug] = {
          name: bookName,
          chapters: chapterURLs.length,
          version: currentVersion(),
          versionScheme: 'book-content-v1',
          updatedAt: Date.now()
        };
        writeJSON(OFFLINE_BOOKS_KEY, books);
        state = 'idle';
        downloaded = true;
        lastError = '';
        render();
      }).catch(function (err) {
        state = 'idle';
        var quota = !!(err && (err.name === 'QuotaExceededError' || err.code === 22));
        lastError = quota ? '存储空间不足，无法下载本卷。' : (wasDownloaded ? '更新失败，已保留原离线内容。' : '下载失败，请检查网络后重试。');
        if (wasDownloaded) {
          downloaded = true;
          render();
          return;
        }
        downloaded = false;
        clearBookPages().then(function () { render(); }, function () { render(); });
      });
    }
    function removeBook() {
      if (state !== 'idle') return;
      if (!window.confirm('删除《' + bookName + '》的离线内容？')) return;
      state = 'removing';
      lastError = '';
      render();
      Promise.all([clearBookPages(), clearBookPagesFrom(PAGES_CACHE)]).then(function () {
        var books = getBooks();
        if (books[slug]) {
          delete books[slug];
          writeJSON(OFFLINE_BOOKS_KEY, books);
        }
        state = 'idle';
        downloaded = false;
        render();
      }, function () {
        state = 'idle';
        lastError = '删除失败，请重试。';
        render();
      });
    }

    downloadBtn.addEventListener('click', downloadBook);
    removeBtn.addEventListener('click', removeBook);
    window.addEventListener('online', function () {
      lastError = '';
      if (state === 'idle') refresh(); else render();
    });
    window.addEventListener('offline', function () {
      if (state === 'idle') render();
    });
    var swReady = false;
    var swReadyTimer = setTimeout(function () {
      if (!swReady) markUnavailable();
    }, 3500);
    navigator.serviceWorker.ready.then(function () {
      swReady = true;
      clearTimeout(swReadyTimer);
      if (state === 'idle') refresh();
    }).catch(function () {
      clearTimeout(swReadyTimer);
      markUnavailable();
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initOfflineBook);
  } else {
    initOfflineBook();
  }
})();
