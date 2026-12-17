/* Sigao service worker: offline reading for visited pages, downloaded books, full-site package and assets. */
(function () {
  'use strict';
  // Stable cache names survive releases. The active full-site page cache is
  // content-addressed (sigao-site-<hash>-<ts>) and selected via a pointer
  // stored in SITE_META, so updates can stage a complete replacement before
  // switching atomically.
  var OFFLINE = 'sigao-offline-v1';
  var PAGES = 'sigao-pages-v1';
  var SITE_META = 'sigao-site-meta-v1';
  var ASSETS = 'sigao-assets-v1';
  var KEEP = [OFFLINE, PAGES, ASSETS, SITE_META];
  var CACHE_PREFIX = 'sigao-';
  var SITE_ACTIVE_PATH = '/__sigao_offline_site_active__';
  var MAX_RUNTIME_PAGES = 80;

  function activeSiteCacheName() {
    return caches.open(SITE_META).then(function (cache) {
      return cache.match(new Request(self.location.origin + SITE_ACTIVE_PATH));
    }).then(function (res) {
      if (!res) return '';
      return res.json().then(function (value) {
        return value && typeof value.cacheName === 'string' ? value.cacheName : '';
      }, function () { return ''; });
    }).catch(function () { return ''; });
  }

  function openSiteCache() {
    return activeSiteCacheName().then(function (name) {
      if (!name) return null;
      return caches.open(name);
    });
  }

  function offlinePage() {
    var html = '<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>离线 · 思高小助手</title>' +
      '<style>html{background:#f8f2ea;color:#2a2220;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif}body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:1.5rem;box-sizing:border-box}.box{max-width:26rem;text-align:center}h1{font-family:"Songti SC","Noto Serif CJK SC",serif;font-size:1.6rem;margin:0 0 .7rem}p{line-height:1.8;color:#554741}a{display:inline-flex;align-items:center;justify-content:center;min-height:44px;margin:1rem .25rem 0;padding:.5rem 1.1rem;border:1px solid #dccdbf;border-radius:10px;color:#7c1f2d;text-decoration:none}</style></head>' +
      '<body><div class="box"><h1>当前离线</h1><p>此页面尚未缓存或离线下载。已离线下载的书卷或全站离线包可从首页、我的收藏或最近阅读打开；本地搜索需先下载全站离线包，AI 读经辅助需要联网。</p><div><a href="/">返回首页</a><a href="/bookmarks/">我的收藏</a></div></div></body></html>';
    return new Response(html, { status: 200, headers: { 'Content-Type': 'text/html; charset=utf-8' } });
  }

  function trimCache(cache, max) {
    return cache.keys().then(function (keys) {
      if (keys.length <= max) return;
      return Promise.all(keys.slice(0, keys.length - max).map(function (req) {
        return cache.delete(req);
      }));
    });
  }

  function matchPage(cache, req, url) {
    return cache.match(req, { ignoreSearch: true }).then(function (hit) {
      if (hit || url.pathname === '/' || url.pathname.charAt(url.pathname.length - 1) === '/') return hit;
      return cache.match(new Request(url.origin + url.pathname + '/'), { ignoreSearch: true });
    });
  }

  function findCachedPage(req, url) {
    return caches.open(PAGES).then(function (cache) {
      return matchPage(cache, req, url);
    }).then(function (hit) {
      if (hit) return hit;
      return openSiteCache().then(function (cache) {
        return cache ? matchPage(cache, req, url) : null;
      });
    }).then(function (hit) {
      if (hit) return hit;
      return caches.open(OFFLINE).then(function (cache) {
        return matchPage(cache, req, url);
      });
    });
  }

  function findOfflineManagerPage(req, url) {
    return caches.open(PAGES).then(function (cache) {
      return matchPage(cache, req, url);
    }).then(function (hit) {
      if (hit) return hit;
      return openSiteCache().then(function (cache) {
        return cache ? matchPage(cache, req, url) : null;
      });
    }).then(function (hit) {
      if (hit) return hit;
      return caches.open(OFFLINE).then(function (cache) {
        return matchPage(cache, req, url);
      });
    });
  }

  function findSearchShell() {
    return openSiteCache().then(function (cache) {
      if (!cache) return null;
      return cache.match(new Request(self.location.origin + '/offline-search/'), { ignoreSearch: true });
    });
  }

  function isSearchPath(path) {
    return path === '/search' || path.indexOf('/search/') === 0;
  }

  self.addEventListener('install', function () {
    self.skipWaiting();
  });

  self.addEventListener('activate', function (event) {
    event.waitUntil(
      activeSiteCacheName().then(function (activeSite) {
        return caches.keys().then(function (keys) {
          return Promise.all(keys.map(function (key) {
            if (KEEP.indexOf(key) >= 0) return;
            if (key === activeSite) return;
            if (key.indexOf(CACHE_PREFIX) === 0) return caches.delete(key);
          }));
        });
      }).then(function () { return self.clients.claim(); })
    );
  });

  self.addEventListener('fetch', function (event) {
    var req = event.request;
    if (req.method !== 'GET') return;
    var url;
    try { url = new URL(req.url); } catch (e) { return; }
    if (url.origin !== self.location.origin) return;
    var path = url.pathname;
    if (path.indexOf('/api/') === 0 || path.indexOf('/admin/') === 0 || path === '/healthz' || path.indexOf('/sw.js') === 0) {
      return;
    }
    if (path.indexOf('/assets/') === 0) {
      if (path.indexOf('/assets/offline-bundle-') === 0 || path.indexOf('/assets/offline-book-') === 0) return;
      event.respondWith(
        caches.open(ASSETS).then(function (cache) {
          return cache.match(req).then(function (hit) {
            if (hit) return hit;
            return fetch(req).then(function (res) {
              if (res && res.status === 200 && res.type === 'basic') {
                var copy = res.clone();
                cache.put(req, copy).catch(function () {});
              }
              return res;
            });
          });
        })
      );
      return;
    }
    if (req.mode === 'navigate') {
      event.respondWith(
        fetch(req).then(function (res) {
          if (!isSearchPath(path) && res && res.status === 200 && res.type === 'basic') {
            var copy = res.clone();
            var saving = caches.open(PAGES).then(function (cache) {
              return cache.put(req, copy).then(function () {
                return trimCache(cache, MAX_RUNTIME_PAGES);
              });
            }).catch(function () {});
            try { event.waitUntil(saving); } catch (e) {}
          }
          return res;
        }).catch(function () {
          if (isSearchPath(path)) {
            return findSearchShell().then(function (hit) {
              return hit || offlinePage();
            });
          }
          if (path === '/offline/' || path === '/offline') {
            return findOfflineManagerPage(req, url).then(function (hit) {
              return hit || offlinePage();
            });
          }
          return findCachedPage(req, url).then(function (hit) {
            return hit || offlinePage();
          });
        })
      );
    }
  });
})();
