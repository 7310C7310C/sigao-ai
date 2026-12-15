(function () {
  'use strict';

  var THEME_KEY = 'sigao.theme';
  var FONT_KEY = 'sigao.fontSize';
  var PROGRESS_KEY = 'sigao.progress.v2';
  var HISTORY_KEY = 'sigao.history.v2';
  var FONT_SIZES = [14, 18, 22];
  var MAX_HISTORY = 100;
  var PROGRESS_MAX_AGE = 30 * 24 * 60 * 60 * 1000;
  var PATH_RE = /^\/book\/[^/?#\s]+\/\d+\/?$/;

  function prefersReducedMotion() {
    try {
      return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    } catch (e) {
      return false;
    }
  }

  function toArray(list) {
    return Array.prototype.slice.call(list || []);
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
    storageSet(key, JSON.stringify(value));
  }

  function toPositiveInt(value) {
    var n = typeof value === 'number' ? value : parseInt(value, 10);
    return isFinite(n) && n > 0 ? Math.floor(n) : 0;
  }
  function toNonNegativeInt(value) {
    var n = typeof value === 'number' ? value : parseInt(value, 10);
    return isFinite(n) && n >= 0 ? Math.floor(n) : -1;
  }
  function isSafePath(path) {
    return typeof path === 'string' && PATH_RE.test(path);
  }

  function normalizeEntry(obj) {
    if (!obj || typeof obj !== 'object') return null;
    if (!isSafePath(obj.path)) return null;
    var bookName = typeof obj.bookName === 'string' ? obj.bookName.trim() : '';
    if (!bookName) return null;
    var chapter = toPositiveInt(obj.chapter);
    if (!chapter) return null;
    var line = toNonNegativeInt(obj.line);
    if (line < 0) return null;
    var offset = typeof obj.offset === 'number' && isFinite(obj.offset) ? Math.round(obj.offset) : null;
    var ts = typeof obj.ts === 'number' && isFinite(obj.ts) && obj.ts > 0 ? obj.ts : 0;
    if (!ts) return null;
    return {
      bookSlug: typeof obj.bookSlug === 'string' ? obj.bookSlug : '',
      bookName: bookName,
      chapter: chapter,
      line: line,
      offset: offset,
      path: obj.path,
      ts: ts
    };
  }

  function getProgress() {
    return normalizeEntry(readJSON(PROGRESS_KEY, null));
  }
  function getProgressForPath(path) {
    var current = getProgress();
    if (current && current.path === path) return current;
    var hist = getHistory();
    for (var i = 0; i < hist.length; i++) {
      if (hist[i].path === path) return hist[i];
    }
    return null;
  }
  function getHistory() {
    var arr = readJSON(HISTORY_KEY, []);
    if (!Array.isArray(arr)) return [];
    var out = [];
    for (var i = 0; i < arr.length && out.length < MAX_HISTORY; i++) {
      var entry = normalizeEntry(arr[i]);
      if (entry) out.push(entry);
    }
    return out;
  }
  function isFreshProgress(p) {
    if (!p) return false;
    var age = Date.now() - p.ts;
    return age >= -24 * 60 * 60 * 1000 && age <= PROGRESS_MAX_AGE;
  }

  function saveReadingEntry(entry) {
    var hist = getHistory().filter(function (item) {
      return item.path !== entry.path;
    });
    hist.unshift(entry);
    if (hist.length > MAX_HISTORY) hist = hist.slice(0, MAX_HISTORY);
    writeJSON(PROGRESS_KEY, entry);
    writeJSON(HISTORY_KEY, hist);
  }

  function relativeTime(ts) {
    var diff = Date.now() - ts;
    if (!isFinite(diff) || diff < 60000) return '刚刚';
    var mins = Math.floor(diff / 60000);
    if (mins < 60) return mins + ' 分钟前';
    var hours = Math.floor(mins / 60);
    if (hours < 24) return hours + ' 小时前';
    var days = Math.floor(hours / 24);
    if (days < 30) return days + ' 天前';
    var d = new Date(ts);
    var pad = function (n) { return n < 10 ? '0' + n : '' + n; };
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
  }

  /* ---------- Settings ---------- */
  function initSettings() {
    var root = document.documentElement;
    var panel = document.getElementById('settings-panel');
    var toggle = document.getElementById('settings-toggle');
    var fontBtns = panel ? toArray(panel.querySelectorAll('[data-action="font-size"]')) : [];
    var themeBtns = panel ? toArray(panel.querySelectorAll('[data-action="theme"]')) : [];

    function readFont() {
      var n = parseInt(storageGet(FONT_KEY), 10);
      return FONT_SIZES.indexOf(n) >= 0 ? n : 18;
    }
    function readTheme() {
      return storageGet(THEME_KEY) === 'dark' ? 'dark' : 'light';
    }
    function applyFont(size) {
      root.style.setProperty('--base-font-size', size + 'px');
      fontBtns.forEach(function (btn) {
        var active = parseInt(btn.getAttribute('data-size'), 10) === size;
        btn.classList.toggle('is-active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      });
    }
    function applyTheme(theme) {
      root.dataset.theme = theme;
      themeBtns.forEach(function (btn) {
        var active = btn.getAttribute('data-theme') === theme;
        btn.classList.toggle('is-active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      });
      var meta = document.querySelector('meta[name="theme-color"]');
      if (meta) meta.setAttribute('content', theme === 'dark' ? '#121212' : '#f8f2ea');
    }

    applyFont(readFont());
    applyTheme(readTheme());

    if (!panel || !toggle) return;

    var closeTimer = null;
    function setOpen(open) {
      if (closeTimer) {
        clearTimeout(closeTimer);
        closeTimer = null;
      }
      if (open) {
        panel.hidden = false;
        if (window.requestAnimationFrame) {
          window.requestAnimationFrame(function () { if (!panel.hidden && !closeTimer) panel.classList.add('is-open'); });
        } else {
          panel.classList.add('is-open');
        }
      } else {
        panel.classList.remove('is-open');
        var delay = prefersReducedMotion() ? 0 : 160;
        closeTimer = setTimeout(function () {
          panel.hidden = true;
          closeTimer = null;
        }, delay);
      }
      toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
    }

    toggle.addEventListener('click', function () {
      setOpen(panel.hidden);
    });

    panel.addEventListener('click', function (e) {
      var target = e.target;
      if (!target || typeof target.closest !== 'function') return;
      var btn = target.closest('button[data-action]');
      if (!btn) return;
      var action = btn.getAttribute('data-action');
      if (action === 'font-size') {
        var size = parseInt(btn.getAttribute('data-size'), 10);
        if (FONT_SIZES.indexOf(size) >= 0) {
          storageSet(FONT_KEY, String(size));
          applyFont(size);
        }
      } else if (action === 'theme') {
        var theme = btn.getAttribute('data-theme');
        if (theme === 'light' || theme === 'dark') {
          storageSet(THEME_KEY, theme);
          applyTheme(theme);
        }
      }
    });

    document.addEventListener('click', function (e) {
      if (panel.hidden) return;
      var t = e.target;
      if (panel.contains(t) || toggle.contains(t)) return;
      setOpen(false);
    });

    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && !panel.hidden) {
        setOpen(false);
        try { toggle.focus(); } catch (err) {}
      }
    });
  }

  /* ---------- Chapter reading progress ---------- */
  function initChapterProgress() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var verses = toArray(document.querySelectorAll('.verse[data-line]'));
    if (!verses.length) return;

    if ('scrollRestoration' in history) {
      try { history.scrollRestoration = 'manual'; } catch (e0) {}
    }
    var bookSlug = root.getAttribute('data-book-slug') || '';
    var bookName = root.getAttribute('data-book-name') || '';
    var chapter = toPositiveInt(root.getAttribute('data-chapter'));
    if (!bookName || !chapter) return;
    var path = location.pathname;

    var initialDone = false;
    var scrollTimer = null;

    function verseByLine(line) {
      return document.getElementById('v-' + line);
    }
    function readingLinePx() {
      var header = document.querySelector('.site-header');
      var headerH = header ? header.getBoundingClientRect().height : 0;
      return headerH + Math.min(window.innerHeight * 0.22, 140);
    }
    function computePosition() {
      var readingLine = readingLinePx();
      var best = null;
      for (var i = 0; i < verses.length; i++) {
        var rect = verses[i].getBoundingClientRect();
        if (rect.bottom > readingLine) { best = verses[i]; break; }
      }
      if (!best) best = verses[verses.length - 1];
      var line = toNonNegativeInt(best.getAttribute('data-line'));
      if (line < 0) return null;
      return {
        line: line,
        offset: Math.round(best.getBoundingClientRect().top - readingLine)
      };
    }
    function persist(pos) {
      if (!pos || pos.line === null || pos.line < 0) return;
      saveReadingEntry({
        bookSlug: bookSlug,
        bookName: bookName,
        chapter: chapter,
        line: pos.line,
        offset: pos.offset,
        path: path,
        ts: Date.now()
      });
    }

    // Restore: hash #v-N takes priority; otherwise same-path saved progress.
    var targetEl = null;
    var restoreOffset = null;
    var m = /^#v-(\d+)$/.exec(location.hash || '');
    if (m) {
      var hashEl = verseByLine(parseInt(m[1], 10));
      if (hashEl) { targetEl = hashEl; }
    }
    if (!targetEl) {
      var prog = getProgressForPath(path);
      if (prog) {
        var progEl = verseByLine(prog.line);
        if (progEl) {
          targetEl = progEl;
          if (typeof prog.offset === 'number' && isFinite(prog.offset)) restoreOffset = prog.offset;
        }
      }
    }
    function restorePosition() {
      if (!targetEl) return;
      if (restoreOffset === null) {
        try {
          targetEl.scrollIntoView({ block: 'center' });
        } catch (e) {
          try { targetEl.scrollIntoView(); } catch (e2) {}
        }
      } else {
        var delta = targetEl.getBoundingClientRect().top - readingLinePx() - restoreOffset;
        try { window.scrollTo(0, Math.max(0, window.scrollY + delta)); } catch (e3) {}
      }
    }
    if (targetEl) {
      restorePosition();
      if (window.requestAnimationFrame) {
        window.requestAnimationFrame(function () { window.requestAnimationFrame(restorePosition); });
      }
      window.addEventListener('load', restorePosition, { once: true });
    }

    // Save initial position after 500ms.
    setTimeout(function () {
      persist(computePosition());
      initialDone = true;
    }, 500);

    function onScroll() {
      if (!initialDone) return;
      if (scrollTimer) return;
      scrollTimer = setTimeout(function () {
        scrollTimer = null;
        persist(computePosition());
      }, 250);
    }
    window.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll, { passive: true });
  }

  /* ---------- Home: continue / recent cards ---------- */
  function fillReadingCard(card, opts) {
    while (card.firstChild) card.removeChild(card.firstChild);
    var a = document.createElement('a');
    a.className = 'reading-card-link';
    a.href = opts.href;
    var kicker = document.createElement('p');
    kicker.className = 'reading-kicker';
    kicker.textContent = opts.kicker;
    var title = document.createElement('p');
    title.className = 'reading-title';
    title.textContent = opts.title;
    a.appendChild(kicker);
    a.appendChild(title);
    if (opts.meta) {
      var meta = document.createElement('p');
      meta.className = 'reading-meta';
      meta.textContent = opts.meta;
      a.appendChild(meta);
    }
    card.appendChild(a);
    card.hidden = false;
  }

  function initHomeReading() {
    var section = document.getElementById('reading-home');
    if (!section) return;
    var contCard = document.getElementById('continue-card');
    var recCard = document.getElementById('recent-card');
    var show = false;

    if (contCard) {
      var prog = getProgress();
      if (prog && isFreshProgress(prog)) {
        fillReadingCard(contCard, {
          href: prog.path,
          kicker: '继续阅读',
          title: prog.bookName + ' 第 ' + prog.chapter + ' 章',
          meta: '回到上次阅读位置'
        });
        show = true;
      } else {
        contCard.hidden = true;
      }
    }
    if (recCard) {
      var hist = getHistory();
      if (hist.length > 0) {
        fillReadingCard(recCard, {
          href: '/recent/',
          kicker: '最近阅读',
          title: '共 ' + hist.length + ' 条阅读记录',
          meta: '查看全部记录'
        });
        show = true;
      } else {
        recCard.hidden = true;
      }
    }
    section.hidden = !show;
  }

  /* ---------- Recent page ---------- */
  function initRecentPage() {
    var page = document.getElementById('recent-page');
    if (!page) return;
    var list = document.getElementById('recent-list');
    if (!list) return;
    var clearBtn = document.getElementById('recent-clear');

    function render() {
      var items = getHistory();
      while (list.firstChild) list.removeChild(list.firstChild);
      if (!items.length) {
        var p = document.createElement('p');
        p.className = 'muted recent-empty';
        p.textContent = '暂无阅读记录，去首页开始阅读吧。';
        list.appendChild(p);
        if (clearBtn) clearBtn.hidden = true;
        return;
      }
      if (clearBtn) clearBtn.hidden = false;
      var ul = document.createElement('ul');
      ul.className = 'recent-list';
      items.forEach(function (item) {
        var li = document.createElement('li');
        li.className = 'recent-item';
        var a = document.createElement('a');
        a.href = item.path;
        var title = document.createElement('span');
        title.className = 'recent-title';
        title.textContent = item.bookName + ' 第 ' + item.chapter + ' 章';
        var time = document.createElement('span');
        time.className = 'recent-time';
        time.textContent = relativeTime(item.ts);
        a.appendChild(title);
        a.appendChild(time);
        li.appendChild(a);
        ul.appendChild(li);
      });
      list.appendChild(ul);
    }

    if (clearBtn) {
      clearBtn.addEventListener('click', function () {
        storageRemove(PROGRESS_KEY);
        storageRemove(HISTORY_KEY);
        render();
      });
    }
    render();
  }

  /* ---------- Back to top ---------- */
  function initBackToTop() {
    var btn = document.getElementById('back-to-top');
    if (!btn) return;
    function update() {
      var y = window.scrollY || window.pageYOffset || document.documentElement.scrollTop || 0;
      var show = y >= 320;
      btn.classList.toggle('is-visible', show);
      btn.setAttribute('aria-hidden', show ? 'false' : 'true');
    }
    function goTop() {
      try {
        window.scrollTo({ top: 0, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
      } catch (e) {
        window.scrollTo(0, 0);
      }
    }
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update, { passive: true });
    btn.addEventListener('click', goTop);
    update();
  }

  /* ---------- Lazy AI panel script loader ---------- */
  function initAILoader() {
    var root = document.querySelector('main[data-ai-script]');
    if (!root) return;
    var scriptURL = root.getAttribute('data-ai-script');
    var buttons = toArray(document.querySelectorAll('.ai-btn[data-ai-function]'));
    if (!scriptURL || !buttons.length) return;
    var state = 'idle';
    var pendingBtn = null;

    function ready() {
      return !!(window.SigaoAI && typeof window.SigaoAI.open === 'function');
    }
    function activate(btn) {
      if (!ready()) return;
      window.SigaoAI.open(btn);
    }
    function load() {
      if (state === 'loading' || state === 'ready') return;
      state = 'loading';
      var s = document.createElement('script');
      s.src = scriptURL;
      s.async = true;
      s.onload = function () {
        if (ready()) {
          state = 'ready';
          if (pendingBtn) {
            var btn = pendingBtn;
            pendingBtn = null;
            activate(btn);
          }
        } else {
          state = 'failed';
          pendingBtn = null;
        }
      };
      s.onerror = function () {
        state = 'failed';
        pendingBtn = null;
      };
      document.head.appendChild(s);
    }
    buttons.forEach(function (btn) {
      btn.addEventListener('click', function () {
        if (ready()) {
          activate(btn);
          return;
        }
        if (state === 'failed') state = 'idle';
        pendingBtn = btn;
        load();
      });
      btn.addEventListener('mouseenter', load, { once: true });
      btn.addEventListener('focus', load, { once: true });
      btn.addEventListener('touchstart', load, { passive: true, once: true });
    });
  }

  /* ---------- Lazy next-chapter prefetch ---------- */
  function initLazyPrefetch() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var nextUrl = root.getAttribute('data-next-url');
    if (!nextUrl) return;
    var done = false;
    function prefetch() {
      if (done) return;
      done = true;
      var link = document.createElement('link');
      link.rel = 'prefetch';
      link.href = nextUrl;
      document.head.appendChild(link);
    }
    var nextLinks = document.querySelectorAll('.chapter-nav a[rel="next"], .chapter-nav a.nav-next');
    for (var i = 0; i < nextLinks.length; i++) {
      nextLinks[i].addEventListener('mouseenter', prefetch, { once: true });
      nextLinks[i].addEventListener('focus', prefetch, { once: true });
      nextLinks[i].addEventListener('touchstart', prefetch, { passive: true, once: true });
    }
  }

  /* ---------- Keyboard chapter navigation ---------- */
  function initKeyboardNav() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    document.addEventListener('keydown', function (e) {
      if (e.defaultPrevented) return;
      if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      var aiPanel = document.getElementById('ai-panel');
      if (aiPanel && !aiPanel.hidden) return;
      var t = e.target;
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT' || t.isContentEditable)) return;
      var selector = e.key === 'ArrowLeft' ? '.nav-prev' : '.nav-next';
      var link = root.querySelector(selector) || document.querySelector(selector);
      if (!link || link.tagName !== 'A') return;
      var href = link.getAttribute('href');
      if (!href) return;
      e.preventDefault();
      window.location.href = href;
    });
  }

  function init() {
    initSettings();
    initChapterProgress();
    initHomeReading();
    initRecentPage();
    initBackToTop();
    initAILoader();
    initLazyPrefetch();
    initKeyboardNav();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
