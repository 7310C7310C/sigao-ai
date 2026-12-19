(function () {
  'use strict';

  var THEME_KEY = 'sigao.theme';
  var FONT_KEY = 'sigao.fontSize';
  var PROGRESS_KEY = 'sigao.progress.v2';
  var HISTORY_KEY = 'sigao.history.v2';
  var FONT_SIZES = [14, 18, 22];
  var MAX_HISTORY = 100;
  var PROGRESS_MAX_AGE = 30 * 24 * 60 * 60 * 1000;
  var BOOKMARKS_KEY = 'sigao.bookmarks.v1';
  var SCRIPT_KEY = 'sigao.script';
  var LINE_KEY = 'sigao.lineHeight';
  var SPACE_KEY = 'sigao.verseSpacing';
  var COLUMNS_KEY = 'sigao.columns';
  var SEARCH_FILTERS_KEY = 'sigao.searchFilters';
  var BACKUP_KEYS = [THEME_KEY, FONT_KEY, LINE_KEY, SPACE_KEY, COLUMNS_KEY, SCRIPT_KEY, PROGRESS_KEY, HISTORY_KEY, BOOKMARKS_KEY, SEARCH_FILTERS_KEY];
  var MAX_BOOKMARKS = 500;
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
    var lineBtns = panel ? toArray(panel.querySelectorAll('[data-action="line-height"]')) : [];
    var spaceBtns = panel ? toArray(panel.querySelectorAll('[data-action="verse-spacing"]')) : [];
    var columnBtns = panel ? toArray(panel.querySelectorAll('[data-action="columns"]')) : [];
    var scriptBtns = panel ? toArray(panel.querySelectorAll('[data-action="script"]')) : [];

    function readFont() {
      var n = parseInt(storageGet(FONT_KEY), 10);
      return FONT_SIZES.indexOf(n) >= 0 ? n : 18;
    }
    function readThemeMode() {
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
    function applyTheme(mode) {
      var resolved = mode === 'dark' ? 'dark' : 'light';
      root.dataset.theme = resolved;
      themeBtns.forEach(function (btn) {
        var active = btn.getAttribute('data-theme') === resolved;
        btn.classList.toggle('is-active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      });
      var meta = document.querySelector('meta[name="theme-color"][data-sigao-theme]');
      if (meta) meta.setAttribute('content', resolved === 'dark' ? '#121212' : '#f8f2ea');
      var scheme = document.querySelector('meta[name="color-scheme"][data-sigao-theme]');
      if (scheme) scheme.setAttribute('content', resolved);
    }
    function markChoice(btns, val, attr) {
      btns.forEach(function (btn) {
        var active = btn.getAttribute(attr) === val;
        btn.classList.toggle('is-active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
      });
    }
    function readChoice(key, allowed, fallback) {
      var v = storageGet(key);
      return allowed.indexOf(v) >= 0 ? v : fallback;
    }
    function applyLineHeight(v) {
      if (v === 'compact' || v === 'loose') root.dataset.lineHeight = v; else delete root.dataset.lineHeight;
      markChoice(lineBtns, v, 'data-value');
    }
    function applyVerseSpacing(v) {
      if (v === 'small' || v === 'large') root.dataset.verseSpacing = v; else delete root.dataset.verseSpacing;
      markChoice(spaceBtns, v, 'data-value');
    }
    function applyColumns(v) {
      if (v === 'two') root.dataset.columns = 'two'; else delete root.dataset.columns;
      markChoice(columnBtns, v, 'data-value');
    }
    function applyScriptChoice(v) { markChoice(scriptBtns, v, 'data-value'); }

    applyFont(readFont());
    applyTheme(readThemeMode());
    applyLineHeight(readChoice(LINE_KEY, ['compact', 'normal', 'loose'], 'normal'));
    applyVerseSpacing(readChoice(SPACE_KEY, ['small', 'normal', 'large'], 'normal'));
    applyColumns(readChoice(COLUMNS_KEY, ['single', 'two'], 'single'));
    applyScriptChoice(readChoice(SCRIPT_KEY, ['simplified', 'traditional'], 'simplified'));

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
      } else if (action === 'line-height') {
        var lh = btn.getAttribute('data-value');
        if (lh === 'compact' || lh === 'normal' || lh === 'loose') {
          storageSet(LINE_KEY, lh); applyLineHeight(lh);
        }
      } else if (action === 'verse-spacing') {
        var vs = btn.getAttribute('data-value');
        if (vs === 'small' || vs === 'normal' || vs === 'large') {
          storageSet(SPACE_KEY, vs); applyVerseSpacing(vs);
        }
      } else if (action === 'columns') {
        var col = btn.getAttribute('data-value');
        if (col === 'single' || col === 'two') {
          storageSet(COLUMNS_KEY, col); applyColumns(col);
        }
      } else if (action === 'script') {
        var sc = btn.getAttribute('data-value');
        if (sc === 'simplified' || sc === 'traditional') {
          storageSet(SCRIPT_KEY, sc); window.location.reload();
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
    card.appendChild(a);
    card.hidden = false;
  }

  function initHomeReading() {
    var section = document.getElementById('reading-home');
    if (!section) return;
    var contCard = document.getElementById('continue-card');
    var recCard = document.getElementById('recent-card');
    var markCard = document.getElementById('bookmark-card');
    var visible = 0;

    if (contCard) {
      var prog = getProgress();
      if (prog && isFreshProgress(prog)) {
        fillReadingCard(contCard, {
          href: prog.path,
          kicker: '继续阅读',
          title: prog.bookName + ' ' + prog.chapter
        });
        visible++;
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
          title: hist.length + ' 条记录'
        });
        visible++;
      } else {
        recCard.hidden = true;
      }
    }
    if (markCard) {
      var marks = getBookmarks();
      if (marks.length > 0) {
        fillReadingCard(markCard, {
          href: '/bookmarks/',
          kicker: '我的收藏',
          title: marks.length + ' 条收藏'
        });
        visible++;
      } else {
        markCard.hidden = true;
      }
    }
    var cardsEl = section.querySelector('.reading-cards');
    if (cardsEl) cardsEl.dataset.count = String(visible);
    section.hidden = visible === 0;
  }

  function initSearchFilters() {
    var form = document.querySelector('.search-page .search-form');
    if (!form) return;
    var testSel = document.getElementById('search-testament');
    var bookSel = document.getElementById('search-book');
    if (!testSel || !bookSel) return;
    function saveFilters() {
      writeJSON(SEARCH_FILTERS_KEY, { testament: testSel.value, book: bookSel.value });
    }
    form.addEventListener('submit', saveFilters);
    testSel.addEventListener('change', function () {
      bookSel.value = '';
      saveFilters();
      if (typeof form.requestSubmit === 'function') form.requestSubmit();
      else form.submit();
    });
    if (form.getAttribute('data-filtered') !== '1' && !(new URLSearchParams(location.search).get('q') || '')) {
      var saved = readJSON(SEARCH_FILTERS_KEY, null);
      if (saved && typeof saved === 'object') {
        if (saved.testament === '旧约' || saved.testament === '新约') testSel.value = saved.testament;
        if (typeof saved.book === 'string' && saved.book) {
          for (var i = 0; i < bookSel.options.length; i++) {
            if (bookSel.options[i].value === saved.book) { bookSel.value = saved.book; break; }
          }
        }
      }
    }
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
      if (!items.length) {
        if (!list.querySelector('.recent-empty')) {
          while (list.firstChild) list.removeChild(list.firstChild);
          var p = document.createElement('p');
          p.className = 'muted recent-empty';
          p.textContent = '暂无阅读记录，去首页开始阅读吧。';
          list.appendChild(p);
        }
        if (clearBtn) clearBtn.hidden = true;
        return;
      }
      while (list.firstChild) list.removeChild(list.firstChild);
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

  /* ---------- Clipboard helper ---------- */
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text).catch(function () { return legacyCopy(text); });
    }
    return legacyCopy(text);
  }
  function legacyCopy(text) {
    return new Promise(function (resolve, reject) {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      var ok = false;
      try { ok = document.execCommand('copy'); } catch (e) {}
      document.body.removeChild(ta);
      if (ok) resolve(); else reject(new Error('copy failed'));
    });
  }

  /* ---------- Local bookmarks (verses only, no account) ---------- */
  function normalizeBookmark(obj) {
    if (!obj || typeof obj !== 'object') return null;
    if (!isSafePath(obj.path)) return null;
    var line = toNonNegativeInt(obj.line);
    if (line < 0) return null;
    var chapter = toPositiveInt(obj.chapter);
    if (!chapter) return null;
    var ts = typeof obj.ts === 'number' && isFinite(obj.ts) && obj.ts > 0 ? obj.ts : 0;
    if (!ts) return null;
    return {
      bookSlug: typeof obj.bookSlug === 'string' ? obj.bookSlug : '',
      bookName: typeof obj.bookName === 'string' ? obj.bookName : '',
      chapter: chapter,
      verseRef: typeof obj.verseRef === 'string' ? obj.verseRef : '',
      line: line,
      text: typeof obj.text === 'string' ? obj.text : '',
      path: obj.path,
      ts: ts
    };
  }
  function getBookmarks() {
    var arr = readJSON(BOOKMARKS_KEY, []);
    if (!Array.isArray(arr)) return [];
    var out = [];
    var seen = {};
    for (var i = 0; i < arr.length && out.length < MAX_BOOKMARKS; i++) {
      var entry = normalizeBookmark(arr[i]);
      if (!entry) continue;
      var key = entry.path + '#' + entry.line;
      if (seen[key]) continue;
      seen[key] = true;
      out.push(entry);
    }
    return out;
  }
  function saveBookmarks(items) {
    writeJSON(BOOKMARKS_KEY, items.slice(0, MAX_BOOKMARKS));
  }
  function bookmarkKey(path, line) { return path + '#' + line; }
  function toggleBookmark(entry) {
    var key = bookmarkKey(entry.path, entry.line);
    var items = getBookmarks();
    var idx = -1;
    for (var i = 0; i < items.length; i++) {
      if (bookmarkKey(items[i].path, items[i].line) === key) { idx = i; break; }
    }
    if (idx >= 0) {
      items.splice(idx, 1);
      saveBookmarks(items);
      return false;
    }
    items.unshift(entry);
    saveBookmarks(items);
    return true;
  }
  function initBookmarkButtons() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var bookSlug = root.getAttribute('data-book-slug') || '';
    var bookName = root.getAttribute('data-book-name') || '';
    var chapter = toPositiveInt(root.getAttribute('data-chapter'));
    if (!bookName || !chapter) return;
    var path = location.pathname;
    var marks = getBookmarks();
    var markedMap = Object.create(null);
    for (var mi = 0; mi < marks.length; mi++) {
      markedMap[bookmarkKey(marks[mi].path, marks[mi].line)] = true;
    }
    var popover = document.createElement('div');
    popover.className = 'verse-mark-popover';
    popover.hidden = true;
    var actionBtn = document.createElement('button');
    actionBtn.type = 'button';
    actionBtn.className = 'verse-mark-action';
    actionBtn.textContent = '收藏';
    popover.appendChild(actionBtn);
    document.body.appendChild(popover);
    var active = null;
    var pressing = null;
    function setPressing(meta) {
      if (pressing && pressing !== meta) pressing.verse.classList.remove('is-pressing');
      pressing = meta;
      if (meta) meta.verse.classList.add('is-pressing');
    }
    function clearPressing() {
      if (!pressing) return;
      pressing.verse.classList.remove('is-pressing');
      pressing = null;
    }
    function syncVerse(meta) {
      meta.verse.classList.toggle('is-bookmarked', !!markedMap[meta.key]);
    }
    function findVerseTextRect(vt, x, y) {
      if (typeof x !== 'number' || typeof y !== 'number' || !isFinite(x) || !isFinite(y)) return null;
      try {
        var range = document.createRange();
        range.selectNodeContents(vt);
        var rects = range.getClientRects();
        for (var i = 0; i < rects.length; i++) {
          var r = rects[i];
          if (r.width <= 0 || r.height <= 0) continue;
          if (x >= r.left - 2 && x <= r.right + 2 && y >= r.top - 2 && y <= r.bottom + 2) return r;
        }
      } catch (e) {}
      return null;
    }
    function isOnVerseText(vt, x, y) {
      return !!findVerseTextRect(vt, x, y);
    }
    function openPopover(meta, anchorX, anchorY) {
      if (active && active !== meta) active.verse.classList.remove('is-mark-active');
      active = meta;
      meta.verse.classList.add('is-mark-active');
      var marked = !!markedMap[meta.key];
      actionBtn.textContent = marked ? '取消收藏' : '收藏';
      actionBtn.setAttribute('aria-label', marked ? '取消收藏本节' : '收藏本节');
      popover.hidden = false;
      popover.classList.remove('is-below');
      var rect = meta.vt.getBoundingClientRect();
      var ax = typeof anchorX === 'number' && isFinite(anchorX) ? anchorX : rect.left + rect.width / 2;
      var ay = typeof anchorY === 'number' && isFinite(anchorY) ? anchorY : rect.top + Math.min(rect.height / 2, 24);
      var pw = popover.offsetWidth;
      var ph = popover.offsetHeight;
      var half = pw / 2;
      var x = Math.max(8 + half, Math.min(window.innerWidth - 8 - half, ax));
      var line = findVerseTextRect(meta.vt, ax, ay);
      var lineTop = line ? line.top : rect.top;
      var lineBottom = line ? line.bottom : rect.bottom;
      var gap = 12;
      var top = lineTop - ph - gap;
      var below = false;
      if (top < 8) {
        top = lineBottom + gap;
        below = true;
      }
      if (top + ph > window.innerHeight - 8) top = Math.max(8, window.innerHeight - ph - 8);
      popover.style.left = Math.round(x) + 'px';
      popover.style.top = Math.round(top) + 'px';
      var arrowX = Math.max(14, Math.min(pw - 14, ax - (x - half)));
      popover.style.setProperty('--arrow-x', Math.round(arrowX) + 'px');
      popover.classList.toggle('is-below', below);
    }
    function closePopover() {
      if (active) {
        active.verse.classList.remove('is-mark-active');
        active = null;
      }
      if (popover.hidden) return;
      popover.hidden = true;
    }
    function hasTextSelection() {
      try {
        var sel = window.getSelection();
        return !!(sel && !sel.isCollapsed && String(sel).trim() !== '');
      } catch (e) {
        return false;
      }
    }
    actionBtn.addEventListener('click', function (e) {
      e.stopPropagation();
      if (!active) return;
      var meta = active;
      var added = toggleBookmark({
        bookSlug: bookSlug,
        bookName: bookName,
        chapter: chapter,
        verseRef: meta.verseRef,
        line: meta.line,
        text: meta.text,
        path: path,
        ts: Date.now()
      });
      if (added) markedMap[meta.key] = true;
      else delete markedMap[meta.key];
      syncVerse(meta);
      closePopover();
    });
    document.addEventListener('pointerdown', function (e) {
      if (popover.hidden) return;
      if (popover.contains(e.target)) return;
      closePopover();
    });
    window.addEventListener('scroll', closePopover, { passive: true });
    window.addEventListener('resize', closePopover);
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') closePopover();
    });
    window.addEventListener('pointerup', clearPressing, true);
    window.addEventListener('pointercancel', clearPressing, true);

    var lastPointerType = '';
    var lastPointerPoint = null;
    var pressTimer = null;
    var pressStart = null;
    var suppressNextClick = false;
    function clearPressTimer() {
      if (pressTimer) {
        clearTimeout(pressTimer);
        pressTimer = null;
      }
      pressStart = null;
    }
    function cancelPress() {
      clearPressTimer();
      clearPressing();
    }
    var verses = toArray(document.querySelectorAll('.verse:not(.note)[data-line]'));
    verses.forEach(function (v) {
      var vt = v.querySelector('.vt');
      var vn = v.querySelector('.vn');
      if (!vt || !vn) return;
      var line = toNonNegativeInt(v.getAttribute('data-line'));
      if (line < 0) return;
      var verseRef = vn.textContent.trim();
      var meta = {
        verse: v,
        vt: vt,
        key: bookmarkKey(path, line),
        verseRef: verseRef,
        line: line,
        text: vt.textContent.trim()
      };
      syncVerse(meta);
      v.addEventListener('pointerdown', function (e) {
        lastPointerType = e.pointerType || 'mouse';
        lastPointerPoint = null;
        suppressNextClick = false;
        if (!isOnVerseText(vt, e.clientX, e.clientY)) return;
        if (e.button && e.button !== 0) return;
        lastPointerPoint = { x: e.clientX, y: e.clientY };
        if (lastPointerType === 'mouse') {
          clearPressTimer();
          setPressing(meta);
          return;
        }
        cancelPress();
        setPressing(meta);
        pressStart = { x: e.clientX, y: e.clientY, meta: meta };
        pressTimer = setTimeout(function () {
          pressTimer = null;
          if (!pressStart) return;
          var target = pressStart.meta;
          var sx = pressStart.x;
          var sy = pressStart.y;
          pressStart = null;
          suppressNextClick = true;
          try {
            var sel = window.getSelection();
            if (sel) sel.removeAllRanges();
          } catch (err) {}
          openPopover(target, sx, sy);
        }, 450);
      });
      v.addEventListener('pointermove', function (e) {
        if (!pressStart || !pressTimer) return;
        if (Math.abs(e.clientX - pressStart.x) > 10 || Math.abs(e.clientY - pressStart.y) > 10) {
          cancelPress();
          lastPointerPoint = null;
        }
      });
      v.addEventListener('pointerup', cancelPress);
      v.addEventListener('pointercancel', cancelPress);
      v.addEventListener('pointerleave', function (e) {
        if (e.pointerType && e.pointerType !== 'mouse') cancelPress();
        else clearPressing();
      });
      v.addEventListener('contextmenu', function (e) {
        if (lastPointerType && lastPointerType !== 'mouse' && lastPointerPoint && isOnVerseText(vt, lastPointerPoint.x, lastPointerPoint.y)) e.preventDefault();
      });
      v.addEventListener('click', function (e) {
        var pointerType = lastPointerType || 'mouse';
        var point = lastPointerPoint;
        var suppressed = suppressNextClick;
        lastPointerType = '';
        lastPointerPoint = null;
        suppressNextClick = false;
        if (suppressed) return;
        if (!e.target || !e.target.closest || e.target.closest('.vt') !== vt) return;
        if (hasTextSelection()) return;
        var ax;
        var ay;
        if (pointerType === 'mouse') {
          ax = e.clientX;
          ay = e.clientY;
          if (!ax && !ay) {
            var vr = vt.getBoundingClientRect();
            ax = vr.left + vr.width / 2;
            ay = vr.top + Math.min(vr.height / 2, 24);
          } else if (!isOnVerseText(vt, ax, ay)) {
            return;
          }
        } else {
          if (!point || !isOnVerseText(vt, point.x, point.y)) return;
          ax = point.x;
          ay = point.y;
        }
        openPopover(meta, ax, ay);
      });
    });
  }

  /* ---------- Chapter tools: copy / share / chapter jump ---------- */
  function initChapterTools() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var bookSlug = root.getAttribute('data-book-slug') || '';
    var chapter = toPositiveInt(root.getAttribute('data-chapter'));
    var count = toPositiveInt(root.getAttribute('data-chapter-count'));
    var bookUrl = root.getAttribute('data-book-url') || ('/book/' + bookSlug + '/');
    if (!bookSlug || !chapter) return;
    var statusEl = document.getElementById('chapter-tool-status');
    var statusTimer = null;
    function setStatus(msg) {
      if (!statusEl) return;
      statusEl.textContent = msg;
      if (statusTimer) clearTimeout(statusTimer);
      statusTimer = setTimeout(function () { statusEl.textContent = ''; }, 2200);
    }
    var jumpWrap = document.getElementById('chapter-jump-wrap');
    var jump = document.getElementById('chapter-jump');
    if (jumpWrap && jump && count > 1) {
      for (var n = 1; n <= count; n++) {
        var opt = document.createElement('option');
        opt.value = String(n);
        opt.textContent = '第 ' + n + ' 章';
        if (n === chapter) opt.selected = true;
        jump.appendChild(opt);
      }
      jump.addEventListener('change', function () {
        var target = toPositiveInt(jump.value);
        if (target > 0 && target !== chapter) window.location.href = bookUrl + target + '/';
      });
      jumpWrap.hidden = false;
    }
    var shareBtn = document.getElementById('share-chapter');
    if (shareBtn) {
      shareBtn.addEventListener('click', function () {
        var url = location.href;
        if (navigator.share) {
          navigator.share({ title: document.title, url: url }).then(function () {
            setStatus('已分享');
          }).catch(function (err) {
            if (err && err.name === 'AbortError') return;
            copyText(url).then(function () { setStatus('已复制链接'); }, function () { setStatus('分享失败'); });
          });
          return;
        }
        copyText(url).then(function () { setStatus('已复制链接'); }, function () { setStatus('复制失败'); });
      });
    }
    var copyBtn = document.getElementById('copy-chapter');
    if (copyBtn) {
      copyBtn.addEventListener('click', function () {
        var titleEl = document.querySelector('.chapter-head h1');
        var title = titleEl ? titleEl.textContent.trim() : document.title;
        var lines = toArray(document.querySelectorAll('.chapter-text .verse:not(.note) .vt')).map(function (el) {
          return (el.textContent || '').trim();
        }).filter(function (t) { return !!t; });
        copyText(title + '\n\n' + lines.join('\n')).then(function () { setStatus('已复制经文'); }, function () { setStatus('复制失败'); });
      });
    }
  }

  /* ---------- Bookmarks page ---------- */
  function initBookmarksPage() {
    var page = document.getElementById('bookmarks-page');
    if (!page) return;
    var list = document.getElementById('bookmarks-list');
    if (!list) return;
    var clearBtn = document.getElementById('bookmarks-clear');
    function render() {
      var items = getBookmarks();
      if (!items.length) {
        if (!list.querySelector('.recent-empty')) {
          while (list.firstChild) list.removeChild(list.firstChild);
          var p = document.createElement('p');
          p.className = 'muted recent-empty';
          p.textContent = '暂无收藏，长按或点击经文即可收藏。';
          list.appendChild(p);
        }
        if (clearBtn) clearBtn.hidden = true;
        return;
      }
      while (list.firstChild) list.removeChild(list.firstChild);
      if (clearBtn) clearBtn.hidden = false;
      items.forEach(function (item) {
        var card = document.createElement('article');
        card.className = 'bookmark-item';
        var main = document.createElement('div');
        main.className = 'bookmark-main';
        var a = document.createElement('a');
        a.className = 'bookmark-link';
        a.href = item.path + '#v-' + item.line;
        var cite = document.createElement('span');
        cite.className = 'bookmark-cite';
        cite.textContent = (item.bookName || '经文') + ' 第 ' + item.chapter + ' 章' + (item.verseRef ? ' · 第 ' + item.verseRef + ' 节' : '');
        var text = document.createElement('span');
        text.className = 'bookmark-text';
        text.textContent = item.text;
        a.appendChild(cite);
        a.appendChild(text);
        main.appendChild(a);
        var meta = document.createElement('p');
        meta.className = 'bookmark-meta';
        meta.textContent = '收藏于 ' + relativeTime(item.ts);
        main.appendChild(meta);
        var remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'bookmark-remove';
        remove.textContent = '取消';
        remove.setAttribute('aria-label', '取消收藏 ' + cite.textContent);
        remove.addEventListener('click', function () {
          toggleBookmark(item);
          render();
        });
        card.appendChild(main);
        card.appendChild(remove);
        list.appendChild(card);
      });
    }
    if (clearBtn) {
      clearBtn.addEventListener('click', function () {
        storageRemove(BOOKMARKS_KEY);
        render();
      });
    }
    render();
  }

  /* ---------- PWA: install prompt, updates, service worker ---------- */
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
      var p = deferred.userChoice;
      if (p && typeof p.then === 'function') p.then(function () { deferred = null; installBtn.hidden = true; }, function () { deferred = null; installBtn.hidden = true; });
      else { deferred = null; installBtn.hidden = true; }
    });
  }
  function initServiceWorker() {
    if (!('serviceWorker' in navigator)) return;
    var meta = document.querySelector('meta[name="sw-version"]');
    var version = meta ? meta.getAttribute('content') || '' : '';
    var hadController = !!navigator.serviceWorker.controller;
    window.addEventListener('load', function () {
      navigator.serviceWorker.register('/sw.js' + (version ? '?v=' + encodeURIComponent(version) : ''), { updateViaCache: 'none' }).then(function (reg) {
        if (reg.waiting && hadController) showUpdateToast();
        if (reg.installing) {
          reg.installing.addEventListener('statechange', function () {
            if (reg.installing && reg.installing.state === 'installed' && hadController) showUpdateToast();
          });
        }
        reg.addEventListener('updatefound', function () {
          var nw = reg.installing;
          if (!nw) return;
          nw.addEventListener('statechange', function () {
            if (nw.state === 'installed' && hadController) showUpdateToast();
          });
        });
      }).catch(function () {});
      navigator.serviceWorker.addEventListener('controllerchange', function () { if (hadController) showUpdateToast(); });
    });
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
  function initDataTransfer() {
    var exp = document.getElementById('export-data');
    var imp = document.getElementById('import-data');
    var file = document.getElementById('import-data-file');
    if (exp) exp.addEventListener('click', function () {
      var out = { app: 'sigao', version: 1, exportedAt: new Date().toISOString(), keys: {} };
      BACKUP_KEYS.forEach(function (k) { var v = storageGet(k); if (v !== null) out.keys[k] = v; });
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
            BACKUP_KEYS.forEach(function (k) {
              if (typeof data.keys[k] === 'string') storageSet(k, data.keys[k]);
            });
            window.location.reload();
          } catch (e) { if (typeof window.alert === 'function') window.alert('备份文件格式不正确。'); }
          file.value = '';
        };
        reader.readAsText(f);
      });
    }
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
    var actions = document.querySelector('.ai-actions');
    var offlineNote = null;

    function ready() {
      return !!(window.SigaoAI && typeof window.SigaoAI.open === 'function');
    }
    function activate(btn) {
      if (!ready()) return;
      window.SigaoAI.open(btn);
    }
    function showOfflineNote() {
      if (!actions) return;
      if (!offlineNote) {
        offlineNote = document.createElement('p');
        offlineNote.id = 'ai-offline-note';
        offlineNote.className = 'tool-status';
        offlineNote.setAttribute('role', 'status');
        offlineNote.setAttribute('aria-live', 'polite');
        offlineNote.textContent = '当前离线，AI 读经辅助需要联网后使用。';
        actions.appendChild(offlineNote);
      }
      offlineNote.hidden = false;
    }
    function hideOfflineNote() {
      if (offlineNote) offlineNote.hidden = true;
    }
    function loadIfOnline() {
      if (navigator.onLine === false) return;
      load();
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
          hideOfflineNote();
          if (pendingBtn) {
            var btn = pendingBtn;
            pendingBtn = null;
            activate(btn);
          }
        } else {
          state = 'failed';
          pendingBtn = null;
          showOfflineNote();
        }
      };
      s.onerror = function () {
        state = 'failed';
        pendingBtn = null;
        showOfflineNote();
      };
      document.head.appendChild(s);
    }
    window.addEventListener('online', hideOfflineNote);
    buttons.forEach(function (btn) {
      btn.addEventListener('click', function () {
        if (ready()) {
          activate(btn);
          return;
        }
        if (navigator.onLine === false) {
          showOfflineNote();
          return;
        }
        if (state === 'failed') state = 'idle';
        pendingBtn = btn;
        load();
      });
      btn.addEventListener('mouseenter', loadIfOnline, { once: true });
      btn.addEventListener('focus', loadIfOnline, { once: true });
      btn.addEventListener('touchstart', loadIfOnline, { passive: true, once: true });
    });
  }

  /* ---------- Next-chapter prefetch ---------- */
  function initLazyPrefetch() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var nextUrl = root.getAttribute('data-next-url');
    if (!nextUrl) return;
    var done = false;
    function prefetch() {
      if (done || navigator.onLine === false) return;
      done = true;
      var link = document.createElement('link');
      link.rel = 'prefetch';
      link.href = nextUrl;
      link.as = 'document';
      document.head.appendChild(link);
    }
    function schedule() {
      if (navigator.onLine === false) return;
      var conn = navigator.connection;
      if (conn && (conn.saveData || /(^|-)2g$/.test(conn.effectiveType || ''))) return;
      try {
        if (window.matchMedia && window.matchMedia('(prefers-reduced-data: reduce)').matches) return;
      } catch (e) {}
      if (window.requestIdleCallback) {
        window.requestIdleCallback(prefetch, { timeout: 1200 });
      } else {
        setTimeout(prefetch, 600);
      }
    }
    if (document.readyState === 'complete') schedule();
    else window.addEventListener('load', schedule, { once: true });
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
    initScriptConverter();
    initDataTransfer();
    initPWA();
    initBookmarkButtons();
    initChapterTools();
    initChapterProgress();
    initHomeReading();
    initSearchFilters();
    initRecentPage();
    initBookmarksPage();
    initBackToTop();
    initAILoader();
    initLazyPrefetch();
    initKeyboardNav();
    initServiceWorker();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
