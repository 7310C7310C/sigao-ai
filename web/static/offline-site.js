(function () {
  'use strict';
  var SITE_META_CACHE = 'sigao-site-meta-v1';
  var SITE_ACTIVE_PATH = '/__sigao_offline_site_active__';
  var ASSETS_CACHE = 'sigao-assets-v1';
  var OFFLINE_CACHE = 'sigao-offline-v1';
  var PAGES_CACHE = 'sigao-pages-v1';
  var SITE_KEY = 'sigao.offline.site.v1';
  var BOOKS_KEY = 'sigao.offline.books.v1';

  function init() {
    var page = document.getElementById('offline-page');
    if (!page) return;
    var panel = document.getElementById('offline-site-panel');
    var statusEl = document.getElementById('offline-site-status');
    var metaEl = document.getElementById('offline-site-meta');
    var progressEl = document.getElementById('offline-site-progress');
    var progressBar = document.getElementById('offline-site-progress-bar');
    var downloadBtn = document.getElementById('offline-site-download');
    var cancelBtn = document.getElementById('offline-site-cancel');
    var removeBtn = document.getElementById('offline-site-remove');
    var manifestURL = page.getAttribute('data-manifest-url') || '';
    if (!panel || !statusEl || !metaEl || !downloadBtn || !cancelBtn || !removeBtn || !manifestURL) return;
    function markUnavailable() {
      panel.hidden = false;
      statusEl.textContent = '当前离线功能不可用：Service Worker 未启用或注册失败。';
      statusEl.classList.add('is-error');
      downloadBtn.hidden = false;
      downloadBtn.disabled = true;
      cancelBtn.hidden = true;
      removeBtn.hidden = true;
      metaEl.textContent = '';
    }
    if (!('caches' in window) || !('serviceWorker' in navigator) || !navigator.serviceWorker.ready) {
      markUnavailable();
      return;
    }
    var booksList = document.getElementById('offline-books-list');
    var booksEmpty = document.getElementById('offline-books-empty');
    var booksCount = document.getElementById('offline-books-count');
    var booksMessageEl = document.getElementById('offline-books-message');

    var state = 'idle';
    var downloaded = false;
    var siteMeta = null;
    var lastError = '';
    var lastIsError = false;
    var phase = '';
    var progress = { done: 0, total: 0 };
    var lastBundleReport = 0;
    var cancelRequested = false;
    var cancelling = false;
    var controller = null;
    var refreshSeq = 0;
    var bookVersions = {};
    var bookOrder = [];
    var currentSiteVersion = '';
    var currentSiteVersionScheme = '';
    var currentBookVersions = {};
    var currentBookNames = {};
    var storageText = '';
    var storageChecked = false;
    var deltaSlugs = [];
    var bookBusySlug = '';
    var bookMessage = '';
    var bookMessageIsError = false;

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
    function clearNode(node) {
      while (node.firstChild) node.removeChild(node.firstChild);
    }
    function create(tag, className, text) {
      var el = document.createElement(tag);
      if (className) el.className = className;
      if (text != null) el.textContent = text;
      return el;
    }
    function activeKeyURL() {
      return location.origin + SITE_ACTIVE_PATH;
    }
    function normalizePointer(value) {
      if (!value || typeof value !== 'object' || typeof value.cacheName !== 'string' || !value.cacheName) return null;
      if (typeof value.pages !== 'number' || value.pages <= 0) return null;
      if (typeof value.indexURL !== 'string' || !value.indexURL) return null;
      if (typeof value.manifestURL !== 'string') return null;
      return value;
    }
    function readPointer() {
      return caches.open(SITE_META_CACHE).then(function (cache) {
        return cache.match(activeKeyURL());
      }).then(function (res) {
        if (!res) return null;
        return res.json().then(function (value) { return normalizePointer(value); }, function () { return null; });
      }).catch(function () { return null; });
    }
    function writePointer(pointer) {
      return caches.open(SITE_META_CACHE).then(function (cache) {
        return cache.put(activeKeyURL(), new Response(JSON.stringify(pointer), {
          headers: { 'Content-Type': 'application/json' }
        }));
      });
    }
    function changedBookList(oldVersions, newVersions) {
      if (!oldVersions || typeof oldVersions !== 'object' || !newVersions || typeof newVersions !== 'object') return null;
      var out = [];
      Object.keys(newVersions).forEach(function (slug) {
        if (oldVersions[slug] !== newVersions[slug]) out.push(slug);
      });
      Object.keys(oldVersions).forEach(function (slug) {
        if (!Object.prototype.hasOwnProperty.call(newVersions, slug)) out.push(slug);
      });
      return out;
    }
    function changedBooksText(slugs) {
      if (!slugs || !slugs.length) return '';
      var names = slugs.slice(0, 3).map(function (slug) { return currentBookNames[slug] || slug; });
      var text = names.join('、');
      if (slugs.length > 3) text += ' 等';
      return text;
    }
    function formatBytes(n) {
      if (!(n > 0)) return '';
      if (n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
      if (n >= 1024) return Math.round(n / 1024) + ' KB';
      return n + ' B';
    }
    function refreshStorageEstimate() {
      if (storageChecked || !navigator.storage || typeof navigator.storage.estimate !== 'function') return;
      storageChecked = true;
      navigator.storage.estimate().then(function (est) {
        if (est && est.usage > 0) {
          storageText = ' · 占用约 ' + formatBytes(est.usage);
          if (state === 'idle' && downloaded) render(true);
        }
      }).catch(function () {});
    }
    function adoptSiteVersion(pointer) {
      if (!pointer || typeof pointer !== 'object') return pointer;
      if (pointer.versionScheme === 'site-content-v1') return pointer;
      if (!currentSiteVersion || currentSiteVersionScheme !== 'site-content-v1') return pointer;
      pointer.version = currentSiteVersion;
      pointer.versionScheme = 'site-content-v1';
      writePointer(pointer).catch(function () {});
      if (siteMeta === pointer) writeJSON(SITE_KEY, pointer);
      return pointer;
    }
    function clearActivePointer() {
      return caches.open(SITE_META_CACHE).then(function (cache) {
        return cache.delete(activeKeyURL());
      }).catch(function () {});
    }
    function deleteAllKeys(cache) {
      return cache.keys().then(function (keys) {
        return Promise.all(keys.map(function (req) { return cache.delete(req); }));
      });
    }
    function cleanupStaleSiteCaches(keepName) {
      return caches.keys().then(function (keys) {
        return Promise.all(keys.map(function (name) {
          if (name.indexOf('sigao-site-') === 0 && name !== SITE_META_CACHE && name !== keepName) {
            return caches.delete(name);
          }
        }));
      }).catch(function () {});
    }
    function prunePackageAssets(keepManifestURL, keepIndexURL) {
      var keepManifest = abs(keepManifestURL || '');
      var keepIndex = abs(keepIndexURL || '');
      return caches.open(ASSETS_CACHE).then(function (cache) {
        return cache.keys().then(function (keys) {
          return Promise.all(keys.map(function (req) {
            var path = '';
            try { path = new URL(req.url).pathname; } catch (e) {}
            if (path.indexOf('/assets/offline-manifest-') === 0 && req.url !== keepManifest) {
              return cache.delete(req);
            }
            if (path.indexOf('/assets/offline-search-') === 0 && req.url !== keepIndex) {
              return cache.delete(req);
            }
            if (path.indexOf('/assets/offline-bundle-') === 0 || path.indexOf('/assets/offline-book-') === 0) {
              return cache.delete(req);
            }
          }));
        });
      }).catch(function () {});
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
    function setBooksMessage(text, isError) {
      bookMessage = text || '';
      bookMessageIsError = !!isError;
      if (!booksMessageEl) return;
      booksMessageEl.textContent = bookMessage;
      booksMessageEl.hidden = !bookMessage;
      booksMessageEl.classList.toggle('is-error', !!(bookMessage && bookMessageIsError));
    }
    function loadManifestInfo() {
      if (!manifestURL) return Promise.resolve();
      return fetch(manifestURL, { credentials: 'same-origin' }).then(function (res) {
        if (!res || !res.ok) throw new Error('manifest');
        return res.json();
      }).then(function (manifest) {
        currentSiteVersion = (manifest && typeof manifest.version === 'string' && /^[0-9a-f]{12}$/.test(manifest.version)) ? manifest.version : '';
        currentSiteVersionScheme = (manifest && manifest.versionScheme === 'site-content-v1') ? 'site-content-v1' : '';
        if (manifest && manifest.bookVersions && typeof manifest.bookVersions === 'object') {
          bookVersions = manifest.bookVersions;
          currentBookVersions = manifest.bookVersions;
        }
        if (manifest && manifest.bookNames && typeof manifest.bookNames === 'object') {
          currentBookNames = manifest.bookNames;
        }
        if (manifest && Array.isArray(manifest.pages)) {
          var order = [];
          manifest.pages.forEach(function (path) {
            var m = /^\/book\/([^/]+)\/$/.exec(path);
            if (m && order.indexOf(m[1]) === -1) order.push(m[1]);
          });
          bookOrder = order;
        }
        adoptSiteVersion(siteMeta);
        renderBooksList();
        if (swReady && siteMeta) render();
      }).catch(function () {
        renderBooksList();
      });
    }
    function renderBooksList() {
      if (!booksList) return;
      clearNode(booksList);
      var books = readJSON(BOOKS_KEY, {});
      var entries = [];
      if (books && typeof books === 'object') {
        Object.keys(books).forEach(function (slug) {
          var meta = books[slug];
          if (meta && typeof meta === 'object') {
            entries.push({
              slug: slug,
              name: typeof meta.name === 'string' && meta.name ? meta.name : slug,
              chapters: typeof meta.chapters === 'number' ? meta.chapters : 0,
              version: typeof meta.version === 'string' ? meta.version : '',
              versionScheme: typeof meta.versionScheme === 'string' ? meta.versionScheme : ''
            });
          }
        });
      }
      entries.sort(function (a, b) {
        var ia = bookOrder.indexOf(a.slug);
        var ib = bookOrder.indexOf(b.slug);
        if (ia < 0) ia = 100000;
        if (ib < 0) ib = 100000;
        if (ia !== ib) return ia - ib;
        return a.name.localeCompare(b.name, 'zh-CN');
      });
      if (!entries.length) {
        if (booksEmpty) booksEmpty.hidden = false;
        if (booksCount) booksCount.textContent = '';
      } else {
        if (booksEmpty) booksEmpty.hidden = true;
        if (booksCount) booksCount.textContent = '共 ' + entries.length + ' 卷';
        entries.forEach(function (item) {
          var li = create('li', 'offline-book-item');
          li.setAttribute('data-book-slug', item.slug);
          var copy = create('div', 'offline-book-item-copy');
          var link = create('a', 'offline-book-link', item.name);
          link.href = '/book/' + encodeURIComponent(item.slug) + '/';
          copy.appendChild(link);
          var version = (bookVersions && typeof bookVersions[item.slug] === 'string') ? bookVersions[item.slug] : '';
          var mismatch = !!(version && item.versionScheme === 'book-content-v1' && item.version && item.version !== version);
          var status = '已离线 · ' + item.chapters + ' 章';
          if (mismatch) status += ' · 有新版本可更新';
          copy.appendChild(create('p', 'offline-book-meta', status));
          li.appendChild(copy);
          var actions = create('div', 'offline-book-item-actions');
          if (mismatch) {
            var updateLink = create('a', 'btn btn-ghost btn-sm', '更新离线');
            updateLink.href = link.getAttribute('href');
            actions.appendChild(updateLink);
          }
          var deleteBtn = create('button', 'btn btn-ghost btn-sm', '删除离线');
          deleteBtn.type = 'button';
          deleteBtn.disabled = !!(bookBusySlug || state !== 'idle');
          deleteBtn.setAttribute('aria-label', '删除《' + item.name + '》的离线内容');
          deleteBtn.addEventListener('click', function () { removeBook(item.slug, item.name); });
          actions.appendChild(deleteBtn);
          li.appendChild(actions);
          booksList.appendChild(li);
        });
      }
      if (booksMessageEl) {
        booksMessageEl.textContent = bookMessage;
        booksMessageEl.hidden = !bookMessage;
        booksMessageEl.classList.toggle('is-error', !!(bookMessage && bookMessageIsError));
      }
    }
    function deleteBookCache(name, prefix) {
      return caches.open(name).then(function (cache) {
        return cache.keys().then(function (keys) {
          return Promise.all(keys.map(function (req) {
            try {
              if (new URL(req.url).pathname.indexOf(prefix) === 0) return cache.delete(req);
            } catch (e) {}
          }));
        });
      });
    }
    function removeBook(slug, name) {
      if (state !== 'idle' || bookBusySlug) return;
      if (!window.confirm('删除《' + name + '》的离线内容？')) return;
      bookBusySlug = slug;
      setBooksMessage('', false);
      renderBooksList();
      var prefix = '/book/' + slug + '/';
      Promise.all([
        deleteBookCache(OFFLINE_CACHE, prefix),
        deleteBookCache(PAGES_CACHE, prefix)
      ]).then(function () {
        var books = readJSON(BOOKS_KEY, {});
        if (books && typeof books === 'object') {
          delete books[slug];
          writeJSON(BOOKS_KEY, books);
        }
        bookBusySlug = '';
        setBooksMessage('已删除《' + name + '》的离线内容。', false);
        renderBooksList();
      }).catch(function () {
        bookBusySlug = '';
        setBooksMessage('删除失败，请重试。', true);
        renderBooksList();
      });
    }
    function render() {
      panel.hidden = false;
      renderBooksList();
      var online = isOnline();
      if (state === 'downloading') {
        panel.setAttribute('aria-busy', 'true');
        downloadBtn.hidden = true;
        removeBtn.hidden = true;
        cancelBtn.hidden = false;
        cancelBtn.disabled = cancelling;
        cancelBtn.textContent = cancelling ? '正在取消…' : '取消';
        var pct = null;
        if (cancelling) {
          setStatus('正在取消下载…', false);
          if (progress.total > 0) pct = progress.done * 100 / progress.total;
        } else if (phase === 'bundle') {
          if (deltaSlugs.length) {
            var dpct = progress.total > 0 ? progress.done * 100 / progress.total : null;
            setStatus('正在增量更新 ' + deltaSlugs.length + ' 卷离线内容' + (dpct === null ? '…' : ' ' + Math.min(100, Math.floor(dpct)) + '%…'), false);
            if (dpct !== null) pct = dpct;
          } else if (progress.total > 0) {
            pct = progress.done * 100 / progress.total;
            setStatus('正在下载全站离线包 ' + Math.min(100, Math.floor(pct)) + '%…', false);
          } else {
            setStatus('正在下载全站离线包…', false);
          }
        } else if (phase === 'unpack') {
          if (progress.total > 0) pct = progress.done * 100 / progress.total;
          setStatus((deltaSlugs.length ? '正在解包变化书卷 ' : '正在解包离线包 ') + progress.done + ' / ' + progress.total + ' 页…', false);
        } else if (phase === 'pages') {
          if (progress.total > 0) pct = progress.done * 100 / progress.total;
          setStatus((deltaSlugs.length ? '正在增量更新离线包 ' : '正在下载全站离线包 ') + progress.done + ' / ' + progress.total + ' 页…', false);
        } else if (phase === 'assets') {
          setStatus('正在缓存搜索索引与页面资源…', false);
        } else if (phase === 'commit') {
          setStatus('正在启用全站离线包…', false);
          pct = 100;
        } else {
          setStatus('正在准备全站离线下载…', false);
        }
        setProgress(pct);
        metaEl.textContent = '';
        return;
      }
      panel.removeAttribute('aria-busy');
      hideProgress();
      if (state === 'removing') {
        setStatus('正在删除全站离线包…', false);
        downloadBtn.hidden = true;
        cancelBtn.hidden = true;
        removeBtn.hidden = true;
        metaEl.textContent = '';
        return;
      }
      cancelBtn.hidden = true;
      var meta = downloaded ? siteMeta : null;
      if (downloaded && meta) {
        var mismatch = !!(meta.versionScheme === 'site-content-v1' && meta.version && currentSiteVersionScheme === 'site-content-v1' && currentSiteVersion && meta.version !== currentSiteVersion);
        var changed = mismatch ? changedBookList(meta.bookVersions, currentBookVersions) : null;
        var text = '已离线全站 · ' + meta.pages + ' 页 · 本地搜索可用';
        if (mismatch) {
          text += ' · 有新版本可更新';
          if (changed && changed.length && changed.length < Object.keys(currentBookVersions).length) {
            text += '（' + changedBooksText(changed) + ' ' + changed.length + ' 卷变化）';
          }
        }
        if (lastError) text = lastError + ' ' + text;
        setStatus(text, !!(lastError && lastIsError));
        downloadBtn.hidden = !mismatch;
        if (mismatch && changed && changed.length && changed.length < Object.keys(currentBookVersions).length) {
          downloadBtn.textContent = '增量更新 ' + changed.length + ' 卷';
        } else {
          downloadBtn.textContent = '更新全站离线';
        }
        downloadBtn.disabled = !online;
        removeBtn.hidden = false;
        removeBtn.disabled = false;
        metaEl.textContent = '更新于 ' + formatTime(meta.updatedAt) + ' · 含本地搜索索引' + storageText;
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
    function clearBrokenPackage() {
      return clearActivePointer().then(function () {
        return cleanupStaleSiteCaches('');
      }).then(function () {
        return prunePackageAssets('', '');
      }).then(function () {
        storageRemove(SITE_KEY);
      });
    }
    function refresh() {
      if (state !== 'idle') return Promise.resolve();
      var seq = ++refreshSeq;
      return readPointer().then(function (pointer) {
        if (seq !== refreshSeq || state !== 'idle') return;
        if (!pointer) {
          downloaded = false;
          siteMeta = null;
          storageRemove(SITE_KEY);
          return cleanupStaleSiteCaches('').then(function () {
            return prunePackageAssets('', '');
          }).then(function () {
            if (seq === refreshSeq && state === 'idle') render();
          });
        }
        return Promise.all([
          caches.open(pointer.cacheName).then(function (cache) { return cache.keys(); }).catch(function () { return []; }),
          caches.open(ASSETS_CACHE).then(function (cache) { return cache.match(abs(pointer.indexURL)); }).catch(function () { return null; })
        ]).then(function (result) {
          if (seq !== refreshSeq || state !== 'idle') return;
          var complete = result[0].length >= pointer.pages && !!result[1];
          if (complete) {
            downloaded = true;
            siteMeta = pointer;
            adoptSiteVersion(pointer);
            writeJSON(SITE_KEY, pointer);
            render();
            refreshStorageEstimate();
            return;
          }
          downloaded = false;
          siteMeta = null;
          return clearBrokenPackage().then(function () {
            if (seq === refreshSeq && state === 'idle') {
              lastError = '离线包不完整，已清除残留，请下载全站离线包。';
              lastIsError = true;
              render();
            }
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
    function fetchBundle(url, totalSize, onProgress) {
      return fetch(url, fetchOptions()).then(function (res) {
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
            if (cancelRequested) throw abortError();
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
    function manifestToken(url) {
      var m = /offline-manifest-([a-z0-9]+)\.json/i.exec(url || '');
      return m ? m[1] : 'build';
    }
    function finishFailure(err, wasDownloaded, targetCacheName) {
      var cancelled = cancelRequested || (err && err.name === 'AbortError');
      var quota = !!(err && (err.name === 'QuotaExceededError' || err.code === 22));
      state = 'idle';
      phase = '';
      cancelling = false;
      cancelRequested = false;
      deltaSlugs = [];
      var cleanup = Promise.resolve();
      if (targetCacheName) {
        cleanup = cleanup.then(function () {
          return caches.open(targetCacheName).then(deleteAllKeys).catch(function () {}).then(function () {
            return caches.delete(targetCacheName);
          }).catch(function () {});
        });
      }
      cleanup = cleanup.then(function () {
        if (wasDownloaded && siteMeta) {
          return prunePackageAssets(siteMeta.manifestURL, siteMeta.indexURL);
        }
        return prunePackageAssets('', '');
      });
      if (wasDownloaded) {
        downloaded = true;
        lastError = cancelled ? '已取消更新，已保留原离线内容。' : (quota ? '存储空间不足，更新失败，已保留原离线内容。' : '更新失败，已保留原离线内容。');
        lastIsError = !cancelled;
        render();
        cleanup.then(function () { if (state === 'idle') render(); });
        return;
      }
      downloaded = false;
      siteMeta = null;
      storageRemove(SITE_KEY);
      lastError = cancelled ? '已取消下载，未保留不完整内容。' : (quota ? '存储空间不足，无法下载全站离线包。' : '下载全站离线包失败，请检查网络后重试。');
      lastIsError = !cancelled;
      render();
      cleanup.then(function () { if (state === 'idle') render(); });
    }
    function startDownload() {
      if (state !== 'idle' || !isOnline()) return;
      var wasDownloaded = downloaded;
      var targetCacheName = null;
      var manifestVersion = '';
      var manifestVersionScheme = '';
      var manifestBookVersions = {};
      var manifestBookNames = {};
      var incrementalSlugs = null;
      deltaSlugs = [];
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
        manifestVersion = (typeof manifest.version === 'string' && /^[0-9a-f]{12}$/.test(manifest.version)) ? manifest.version : '';
        manifestVersionScheme = manifest.versionScheme === 'site-content-v1' ? 'site-content-v1' : '';
        manifestBookVersions = (manifest.bookVersions && typeof manifest.bookVersions === 'object') ? manifest.bookVersions : {};
        manifestBookNames = (manifest.bookNames && typeof manifest.bookNames === 'object') ? manifest.bookNames : {};
        currentSiteVersion = manifestVersion;
        currentSiteVersionScheme = manifestVersionScheme;
        currentBookVersions = manifestBookVersions;
        currentBookNames = manifestBookNames;
        var oldMeta = wasDownloaded ? siteMeta : null;
        var changed = (oldMeta && oldMeta.bookVersions) ? changedBookList(oldMeta.bookVersions, manifestBookVersions) : null;
        if (oldMeta && manifestVersionScheme === 'site-content-v1' && oldMeta.versionScheme === 'site-content-v1' &&
            changed && changed.length && changed.length < Object.keys(manifestBookVersions).length && manifest.bookBundles) {
          incrementalSlugs = changed;
        }
        targetCacheName = 'sigao-site-' + manifestToken(manifestURL) + '-' + Date.now();
        progress = { done: 0, total: manifest.pages.length };
        render();
        return caches.open(targetCacheName).then(function (targetCache) {
          return deleteAllKeys(targetCache).then(function () {
            function fetchPage(path) {
              if (cancelRequested) throw abortError();
              var url = abs(path);
              return fetch(url, fetchOptions()).then(function (res) {
                if (!res || !res.ok) throw new Error('page');
                var type = res.headers.get('content-type') || '';
                if (type.indexOf('text/html') === -1) throw new Error('page type');
                return targetCache.put(url, res).then(function () {
                  progress.done += 1;
                  if (progress.done === progress.total || progress.done % 4 === 0) render();
                });
              });
            }
            function fetchBundleAndUnpack() {
              phase = 'bundle';
              progress = { done: 0, total: (typeof manifest.bundleSize === 'number' && manifest.bundleSize > 0) ? manifest.bundleSize : 0 };
              lastBundleReport = 0;
              render();
              return fetchBundle(abs(manifest.bundle), progress.total, function (loaded, total) {
                progress.done = loaded;
                progress.total = total;
                var now = Date.now();
                if ((total > 0 && loaded >= total) || now - lastBundleReport >= 100) {
                  lastBundleReport = now;
                  if (state === 'downloading' && phase === 'bundle') render();
                }
              }).then(function (buffer) {
                if (cancelRequested) throw abortError();
                if (!buffer || buffer.byteLength < 4) throw new Error('bundle content');
                var view = new DataView(buffer);
                var headerLen = view.getUint32(0, false);
                if (headerLen <= 0 || 4 + headerLen > buffer.byteLength) throw new Error('bundle header');
                var headerText = new TextDecoder('utf-8').decode(new Uint8Array(buffer, 4, headerLen));
                var entries = JSON.parse(headerText);
                if (!Array.isArray(entries) || !entries.length) throw new Error('bundle entries');
                var bodyStart = 4 + headerLen;
                var headers = { 'Content-Type': 'text/html; charset=utf-8' };
                if (manifest.csp && typeof manifest.csp === 'string') headers['Content-Security-Policy'] = manifest.csp;
                var bundled = {};
                progress = { done: 0, total: entries.length };
                phase = 'unpack';
                render();
                return runPool(entries, 8, function (entry) {
                  if (cancelRequested) throw abortError();
                  if (!entry || typeof entry.p !== 'string' || typeof entry.o !== 'number' ||
                      typeof entry.l !== 'number' || entry.o < 0 || entry.l <= 0 ||
                      bodyStart + entry.o + entry.l > buffer.byteLength) {
                    throw new Error('bundle entry');
                  }
                  var pageBytes = new Uint8Array(buffer, bodyStart + entry.o, entry.l);
                  var response = new Response(new Blob([pageBytes], { type: 'text/html; charset=utf-8' }), {
                    status: 200,
                    headers: headers
                  });
                  return targetCache.put(abs(entry.p), response).then(function () {
                    bundled[entry.p] = true;
                    progress.done += 1;
                    if (progress.done === progress.total || progress.done % 8 === 0) render();
                  });
                }).then(function () { return bundled; });
              });
            }
            if (incrementalSlugs && incrementalSlugs.length) {
              var oldCacheName = siteMeta ? siteMeta.cacheName : '';
              var shellSet = {'/': 1, '/recent/': 1, '/bookmarks/': 1, '/offline/': 1, '/offline-search/': 1};
              function isChangedPath(path) {
                for (var si = 0; si < incrementalSlugs.length; si++) {
                  if (path.indexOf('/book/' + incrementalSlugs[si] + '/') === 0) return true;
                }
                return false;
              }
              phase = 'pages';
              progress = { done: 0, total: manifest.pages.length };
              render();
              return caches.open(oldCacheName).then(function (oldCache) {
                return runPool(manifest.pages, 8, function (path) {
                  if (cancelRequested) throw abortError();
                  if (shellSet[path] || isChangedPath(path)) return;
                  return oldCache.match(abs(path), { ignoreSearch: true }).then(function (hit) {
                    if (!hit) return;
                    return targetCache.put(abs(path), hit.clone()).then(function () {
                      progress.done += 1;
                      if (progress.done % 32 === 0) render();
                    });
                  });
                }).then(function () {
                  var toFetch = manifest.pages.filter(function (path) { return !!(shellSet[path] || isChangedPath(path)); });
                  progress = { done: 0, total: toFetch.length };
                  phase = 'pages';
                  render();
                  return runPool(toFetch, 4, fetchPage);
                });
              }).then(function () {
                deltaSlugs = incrementalSlugs.slice();
                phase = 'bundle';
                progress = { done: 0, total: incrementalSlugs.length };
                render();
                return runPool(incrementalSlugs, 2, function (slug) {
                  if (cancelRequested) throw abortError();
                  var bb = manifest.bookBundles && manifest.bookBundles[slug];
                  if (!bb || typeof bb.url !== 'string' || !bb.url) {
                    var prefix = '/book/' + slug + '/';
                    var paths = manifest.pages.filter(function (p) { return p.indexOf(prefix) === 0; });
                    return runPool(paths, 4, fetchPage).then(function () {
                      progress.done += 1;
                      if (progress.done === progress.total || progress.done % 2 === 0) render();
                    });
                  }
                  return fetchBundle(abs(bb.url), (typeof bb.size === 'number' && bb.size > 0) ? bb.size : 0, function () {}).then(function (buffer) {
                    if (cancelRequested) throw abortError();
                    if (!buffer || buffer.byteLength < 4) throw new Error('bundle content');
                    var view = new DataView(buffer);
                    var headerLen = view.getUint32(0, false);
                    if (headerLen <= 0 || 4 + headerLen > buffer.byteLength) throw new Error('bundle header');
                    var entries = JSON.parse(new TextDecoder('utf-8').decode(new Uint8Array(buffer, 4, headerLen)));
                    if (!Array.isArray(entries) || !entries.length) throw new Error('bundle entries');
                    var bodyStart = 4 + headerLen;
                    var headers = { 'Content-Type': 'text/html; charset=utf-8' };
                    if (manifest.csp && typeof manifest.csp === 'string') headers['Content-Security-Policy'] = manifest.csp;
                    return runPool(entries, 8, function (entry) {
                      if (cancelRequested) throw abortError();
                      if (!entry || typeof entry.p !== 'string' || typeof entry.o !== 'number' ||
                          typeof entry.l !== 'number' || entry.o < 0 || entry.l <= 0 ||
                          bodyStart + entry.o + entry.l > buffer.byteLength) {
                        throw new Error('bundle entry');
                      }
                      var pageBytes = new Uint8Array(buffer, bodyStart + entry.o, entry.l);
                      return targetCache.put(abs(entry.p), new Response(new Blob([pageBytes], { type: 'text/html; charset=utf-8' }), {
                        status: 200, headers: headers
                      }));
                    }).then(function () {
                      progress.done += 1;
                      if (progress.done === progress.total || progress.done % 2 === 0) render();
                    });
                  });
                });
              }).then(function () {
                return targetCache.keys().then(function (keys) {
                  var have = {};
                  keys.forEach(function (req) {
                    try { have[new URL(req.url).pathname] = true; } catch (e) {}
                  });
                  var missing = manifest.pages.filter(function (p) { return !have[p] && !(p === '/' && have['/index.html']); });
                  if (!missing.length) return;
                  phase = 'pages';
                  progress = { done: manifest.pages.length - missing.length, total: manifest.pages.length };
                  render();
                  return runPool(missing, 4, fetchPage);
                });
              });
            }
            if (typeof manifest.bundle === 'string' && manifest.bundle && typeof TextDecoder !== 'undefined' && typeof DataView !== 'undefined') {
              return fetchBundleAndUnpack().then(function (bundled) {
                if (cancelRequested) throw abortError();
                var remaining = manifest.pages.filter(function (path) { return !bundled[path]; });
                if (!remaining.length) return;
                progress = { done: manifest.pages.length - remaining.length, total: manifest.pages.length };
                phase = 'pages';
                render();
                return runPool(remaining, 4, fetchPage);
              });
            }
            phase = 'pages';
            render();
            return runPool(manifest.pages, 6, fetchPage);
          });
        }).then(function () {
          if (cancelRequested) throw abortError();
          phase = 'assets';
          render();
          return caches.open(ASSETS_CACHE).then(function (assetCache) {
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
          });
        }).then(function () {
          if (cancelRequested) throw abortError();
          phase = 'commit';
          render();
          var pointer = {
            cacheName: targetCacheName,
            manifestURL: manifestURL,
            pages: manifest.pages.length,
            indexURL: manifest.searchIndex,
            version: manifestVersion,
            versionScheme: manifestVersionScheme,
            bookVersions: manifestBookVersions,
            updatedAt: Date.now()
          };
          return writePointer(pointer).then(function () {
            writeJSON(SITE_KEY, pointer);
            siteMeta = pointer;
            downloaded = true;
            state = 'idle';
            phase = '';
            cancelling = false;
            cancelRequested = false;
            lastError = '';
            lastIsError = false;
            deltaSlugs = [];
            storageChecked = false;
            storageText = '';
            render();
            refreshStorageEstimate();
            cleanupStaleSiteCaches(targetCacheName).then(function () {
              return prunePackageAssets(pointer.manifestURL, pointer.indexURL);
            }).catch(function () {});
          });
        });
      }).catch(function (err) {
        finishFailure(err, wasDownloaded, targetCacheName);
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
      clearActivePointer().then(function () {
        return cleanupStaleSiteCaches('');
      }).then(function () {
        return prunePackageAssets('', '');
      }).then(function () {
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
        loadManifestInfo();
      } else {
        render();
      }
    });
    window.addEventListener('offline', function () {
      if (state === 'idle') render();
    });
    window.addEventListener('storage', function (e) {
      if (!e) return;
      if (e.key === SITE_KEY && state === 'idle') refresh();
      if (e.key === BOOKS_KEY) renderBooksList();
    });
    var swReady = false;
    var swReadyTimer = setTimeout(function () {
      if (!swReady) markUnavailable();
    }, 3500);
    loadManifestInfo();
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
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
