(function () {
  'use strict';
  var SITE_CACHE = 'sigao-site-v1';
  var ASSETS_CACHE = 'sigao-assets-v1';
  var SITE_KEY = 'sigao.offline.site.v1';
  var BOOKS_KEY = 'sigao.offline.books.v1';

  function init() {
    var page = document.getElementById('offline-page');
    if (!page) return;
    if (!('caches' in window) || !('serviceWorker' in navigator) || !navigator.serviceWorker.ready) return;
    var panel = document.getElementById('offline-site-panel');
    var statusEl = document.getElementById('offline-site-status');
    var metaEl = document.getElementById('offline-site-meta');
    var downloadBtn = document.getElementById('offline-site-download');
    var cancelBtn = document.getElementById('offline-site-cancel');
    var removeBtn = document.getElementById('offline-site-remove');
    var booksSummary = document.getElementById('offline-books-summary');
    if (!panel || !statusEl || !metaEl || !downloadBtn || !cancelBtn || !removeBtn) return;
    var manifestURL = page.getAttribute('data-manifest-url') || '';
    if (!manifestURL) return;

    var state = 'idle';
    var downloaded = false;
    var siteMeta = null;
    var lastError = '';
    var lastIsError = false;
    var phase = '';
    var progress = { done: 0, total: 0 };
    var cancelRequested = false;
    var cancelling = false;
    var controller = null;
    var refreshSeq = 0;

    function isOnline() {
      return navigator.onLine !== false;
    }
    function storageGet(key) {
      try { return window.localStorage.getItem(key); } catch (e) { return null; }
    }
    function storageSet(key, value) {
      try { window.localStorage.setItem(key, value); return true; } catch (e) { return false; }
    }
    function storageRemove(key) {
      try { window.localStorage.removeItem(key); } catch (e) {}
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
      return storageSet(key, JSON.stringify(value));
    }
    function abs(path) {
      return /^https?:\/\//.test(path) ? path : location.origin + path;
    }
    function getMeta() {
      var meta = readJSON(SITE_KEY, null);
      if (!meta || typeof meta !== 'object' || typeof meta.pages !== 'number' || meta.pages <= 0) return null;
      return meta;
    }
    function currentMeta() {
      return downloaded ? siteMeta : null;
    }
    function isPackageAsset(req) {
      try {
        var path = new URL(req.url).pathname;
        return path.indexOf('/assets/offline-search-') === 0 || path.indexOf('/assets/offline-manifest-') === 0;
      } catch (e) {
        return false;
      }
    }
    function deleteAllKeys(cache) {
      return cache.keys().then(function (keys) {
        return Promise.all(keys.map(function (req) { return cache.delete(req); }));
      });
    }
    function formatTime(ts) {
      if (!ts) return '';
      try {
        var d = new Date(ts);
        var pad = function (n) { return n < 10 ? '0' + n : '' + n; };
        return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
      } catch (e) {
        return '';
      }
    }
    function setStatus(text, isError) {
      statusEl.textContent = text;
      statusEl.classList.toggle('is-error', !!isError);
    }
    function renderBooksSummary() {
      if (!booksSummary) return;
      var books = readJSON(BOOKS_KEY, {});
      var names = [];
      if (books && typeof books === 'object') {
        Object.keys(books).forEach(function (slug) {
          var item = books[slug];
          if (item && typeof item === 'object' && item.name) names.push(item.name);
        });
      }
      if (!names.length) {
        booksSummary.textContent = '尚未按卷下载。';
        return;
      }
      var shown = names.slice(0, 5).join('、');
      if (names.length > 5) shown += ' 等';
      booksSummary.textContent = '已按卷下载：' + shown + '（共 ' + names.length + ' 卷）。';
    }
    function render() {
      panel.hidden = false;
      renderBooksSummary();
      var online = isOnline();
      if (state === 'downloading') {
        panel.setAttribute('aria-busy', 'true');
        downloadBtn.hidden = true;
        removeBtn.hidden = true;
        cancelBtn.hidden = false;
        cancelBtn.disabled = cancelling;
        cancelBtn.textContent = cancelling ? '正在取消…' : '取消';
        if (cancelling) {
          setStatus('正在取消下载…', false);
        } else if (phase === 'pages') {
          setStatus('正在下载全站离线包 ' + progress.done + ' / ' + progress.total + ' 页…', false);
        } else if (phase === 'assets') {
          setStatus('正在缓存搜索索引与页面资源…', false);
        } else if (phase === 'prune') {
          setStatus('正在整理全站离线包…', false);
        } else {
          setStatus('正在准备全站离线下载…', false);
        }
        metaEl.textContent = '';
        return;
      }
      panel.removeAttribute('aria-busy');
      if (state === 'removing') {
        setStatus('正在删除全站离线包…', false);
        downloadBtn.hidden = true;
        cancelBtn.hidden = true;
        removeBtn.hidden = true;
        metaEl.textContent = '';
        return;
      }
      cancelBtn.hidden = true;
      var meta = currentMeta();
      if (downloaded && meta) {
        var mismatch = !!(manifestURL && meta.manifestURL && meta.manifestURL !== manifestURL);
        var text = '已离线全站 · ' + meta.pages + ' 页 · 本地搜索可用';
        if (mismatch) text += ' · 有新版本可更新';
        if (lastError) text = lastError + ' ' + text;
        setStatus(text, !!(lastError && lastIsError));
        downloadBtn.hidden = false;
        downloadBtn.textContent = mismatch ? '更新全站离线' : '重新下载';
        downloadBtn.disabled = !online;
        removeBtn.hidden = false;
        removeBtn.disabled = false;
        metaEl.textContent = '更新于 ' + formatTime(meta.updatedAt) + ' · 含本地搜索索引';
        return;
      }
      metaEl.textContent = '';
      if (!online) {
        setStatus('当前离线，联网后可下载全站离线包。', false);
        downloadBtn.hidden = false;
        downloadBtn.textContent = '下载全站离线包';
        downloadBtn.disabled = true;
        removeBtn.hidden = true;
        return;
      }
      setStatus(lastError || '下载全站离线包后，无网络也可阅读全部经文并使用本地搜索。', !!(lastError && lastIsError));
      downloadBtn.hidden = false;
      downloadBtn.textContent = lastError ? '重试下载' : '下载全站离线包';
      downloadBtn.disabled = false;
      removeBtn.hidden = true;
    }
    function refresh() {
      if (state !== 'idle') return Promise.resolve();
      var seq = ++refreshSeq;
      return Promise.all([caches.open(SITE_CACHE), caches.open(ASSETS_CACHE)]).then(function (opened) {
        var siteCache = opened[0];
        var assetCache = opened[1];
        return siteCache.keys().then(function (keys) {
          var meta = getMeta();
          if (!meta) {
            if (seq !== refreshSeq || state !== 'idle') return;
            downloaded = false;
            siteMeta = null;
            render();
            return;
          }
          return assetCache.match(abs(meta.indexURL || '')).then(function (indexHit) {
            if (seq !== refreshSeq || state !== 'idle') return;
            var complete = keys.length >= meta.pages && !!indexHit;
            if (complete) {
              downloaded = true;
              siteMeta = meta;
              render();
              return;
            }
            downloaded = false;
            siteMeta = null;
            storageRemove(SITE_KEY);
            return Promise.all([
              deleteAllKeys(siteCache),
              assetCache.keys().then(function (assetKeys) {
                return Promise.all(assetKeys.filter(isPackageAsset).map(function (req) { return assetCache.delete(req); }));
              })
            ]).then(function () {
              if (seq === refreshSeq && state === 'idle') {
                lastError = '离线包不完整，已清除残留，请重新下载。';
                lastIsError = true;
                render();
              }
            });
          });
        });
      }).catch(function () {
        if (seq === refreshSeq && state === 'idle') render();
      });
    }
    function abortError() {
      var err = new Error('aborted');
      err.name = 'AbortError';
      return err;
    }
    function fetchOptions() {
      var opts = { credentials: 'same-origin', cache: 'no-store' };
      if (controller) opts.signal = controller.signal;
      return opts;
    }
    function runPool(items, limit, worker) {
      var next = 0;
      var failure = null;
      var runners = [];
      function run() {
        if (failure || cancelRequested || next >= items.length) return Promise.resolve();
        var item = items[next++];
        return Promise.resolve().then(function () {
          return worker(item);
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
    function cleanupPartial() {
      return caches.open(SITE_CACHE).then(function (cache) {
        return deleteAllKeys(cache);
      }).catch(function () {}).then(function () {
        return caches.open(ASSETS_CACHE).then(function (cache) {
          return cache.keys().then(function (keys) {
            return Promise.all(keys.filter(isPackageAsset).map(function (req) { return cache.delete(req); }));
          });
        });
      }).catch(function () {});
    }
    function finishFailure(err, wasDownloaded) {
      var cancelled = cancelRequested || (err && err.name === 'AbortError');
      var quota = !!(err && (err.name === 'QuotaExceededError' || err.code === 22));
      state = 'idle';
      phase = '';
      cancelling = false;
      cancelRequested = false;
      if (wasDownloaded) {
        downloaded = true;
        lastError = cancelled ? '已取消更新，已保留原离线内容。' : (quota ? '存储空间不足，更新失败，已保留原离线内容。' : '更新失败，已保留原离线内容。');
        lastIsError = !cancelled;
        render();
        return;
      }
      downloaded = false;
      siteMeta = null;
      storageRemove(SITE_KEY);
      lastError = cancelled ? '已取消下载，未保留不完整内容。' : (quota ? '存储空间不足，无法下载全站离线包。' : '下载全站离线包失败，请检查网络后重试。');
      lastIsError = !cancelled;
      render();
      cleanupPartial().then(function () {
        if (state === 'idle') render();
      });
    }
    function startDownload() {
      if (state !== 'idle' || !isOnline()) return;
      var wasDownloaded = downloaded;
      state = 'downloading';
      phase = 'manifest';
      progress = { done: 0, total: 0 };
      cancelRequested = false;
      cancelling = false;
      lastError = '';
      lastIsError = false;
      controller = (typeof AbortController !== 'undefined') ? new AbortController() : null;
      render();
      fetch(manifestURL, fetchOptions()).then(function (res) {
        if (!res || !res.ok) throw new Error('manifest');
        return res.json();
      }).then(function (manifest) {
        if (cancelRequested) throw abortError();
        if (!manifest || !Array.isArray(manifest.pages) || !manifest.pages.length ||
            !Array.isArray(manifest.assets) || typeof manifest.searchIndex !== 'string' || !manifest.searchIndex) {
          throw new Error('manifest content');
        }
        var siteCache = null;
        var assetCache = null;
        progress = { done: 0, total: manifest.pages.length };
        phase = 'pages';
        render();
        return Promise.all([caches.open(SITE_CACHE), caches.open(ASSETS_CACHE)]).then(function (opened) {
          siteCache = opened[0];
          assetCache = opened[1];
          return runPool(manifest.pages, 6, function (path) {
            if (cancelRequested) throw abortError();
            var url = abs(path);
            return fetch(url, fetchOptions()).then(function (res) {
              if (!res || !res.ok) throw new Error('page');
              var type = res.headers.get('content-type') || '';
              if (type.indexOf('text/html') === -1) throw new Error('page type');
              return siteCache.put(url, res).then(function () {
                progress.done += 1;
                if (progress.done === progress.total || progress.done % 4 === 0) render();
              });
            });
          });
        }).then(function () {
          if (cancelRequested) throw abortError();
          phase = 'assets';
          render();
          var seen = {};
          var urls = manifest.assets.concat([manifest.searchIndex]).filter(function (path) {
            if (!path || seen[path]) return false;
            seen[path] = true;
            return true;
          });
          return runPool(urls, 4, function (path) {
            if (cancelRequested) throw abortError();
            var url = abs(path);
            return fetch(url, fetchOptions()).then(function (res) {
              if (!res || !res.ok) throw new Error('asset');
              return assetCache.put(url, res);
            });
          });
        }).then(function () {
          if (cancelRequested) throw abortError();
          phase = 'prune';
          render();
          var keep = {};
          manifest.pages.forEach(function (path) { keep[abs(path)] = true; });
          return siteCache.keys().then(function (keys) {
            return Promise.all(keys.map(function (req) {
              if (!keep[req.url]) return siteCache.delete(req);
            }));
          });
        }).then(function () {
          if (cancelRequested) throw abortError();
          var meta = {
            manifestURL: manifestURL,
            pages: manifest.pages.length,
            indexURL: manifest.searchIndex,
            updatedAt: Date.now()
          };
          siteMeta = meta;
          writeJSON(SITE_KEY, meta);
          downloaded = true;
          state = 'idle';
          phase = '';
          cancelling = false;
          cancelRequested = false;
          lastError = '';
          lastIsError = false;
          render();
        });
      }).catch(function (err) {
        finishFailure(err, wasDownloaded);
      });
    }
    function cancelDownload() {
      if (state !== 'downloading' || cancelling) return;
      cancelRequested = true;
      cancelling = true;
      if (controller) {
        try { controller.abort(); } catch (e) {}
      }
      render();
    }
    function removePackage() {
      if (state !== 'idle') return;
      if (!window.confirm('删除全站离线包？')) return;
      state = 'removing';
      lastError = '';
      lastIsError = false;
      render();
      Promise.all([
        caches.open(SITE_CACHE).then(deleteAllKeys),
        caches.open(ASSETS_CACHE).then(function (cache) {
          return cache.keys().then(function (keys) {
            return Promise.all(keys.filter(isPackageAsset).map(function (req) { return cache.delete(req); }));
          });
        })
      ]).then(function () {
        storageRemove(SITE_KEY);
        downloaded = false;
        siteMeta = null;
        state = 'idle';
        render();
      }, function () {
        state = 'idle';
        lastError = '删除失败，请重试。';
        lastIsError = true;
        render();
      });
    }

    downloadBtn.addEventListener('click', startDownload);
    cancelBtn.addEventListener('click', cancelDownload);
    removeBtn.addEventListener('click', removePackage);
    window.addEventListener('online', function () {
      if (state === 'idle') {
        lastError = '';
        lastIsError = false;
        refresh();
      } else {
        render();
      }
    });
    window.addEventListener('offline', function () {
      if (state === 'idle') render();
    });
    window.addEventListener('storage', function (e) {
      if (e && e.key === SITE_KEY && state === 'idle') refresh();
    });
    navigator.serviceWorker.ready.then(function () {
      if (state === 'idle') refresh();
    }).catch(function () {});
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
