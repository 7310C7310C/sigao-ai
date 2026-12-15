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
    var ts = typeof obj.ts === 'number' && isFinite(obj.ts) && obj.ts > 0 ? obj.ts : 0;
    if (!ts) return null;
    return {
      bookSlug: typeof obj.bookSlug === 'string' ? obj.bookSlug : '',
      bookName: bookName,
      chapter: chapter,
      line: line,
      path: obj.path,
      ts: ts
    };
  }

  function getProgress() {
    return normalizeEntry(readJSON(PROGRESS_KEY, null));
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
      if (meta) meta.setAttribute('content', theme === 'dark' ? '#15171b' : '#f7f3ea');
    }

    applyFont(readFont());
    applyTheme(readTheme());

    if (!panel || !toggle) return;

    function setOpen(open) {
      panel.hidden = !open;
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

    var bookSlug = root.getAttribute('data-book-slug') || '';
    var bookName = root.getAttribute('data-book-name') || '';
    var chapter = toPositiveInt(root.getAttribute('data-chapter'));
    if (!bookName || !chapter) return;
    var path = location.pathname;

    var currentLine = null;
    var initialDone = false;
    var scrollTimer = null;

    function verseByLine(line) {
      return document.getElementById('v-' + line);
    }
    function markTarget(el) {
      verses.forEach(function (v) { v.classList.remove('is-target'); });
      if (el) el.classList.add('is-target');
    }
    function computeCurrentLine() {
      var header = document.querySelector('.site-header');
      var headerH = header ? header.getBoundingClientRect().height : 0;
      var readingLine = headerH + Math.min(window.innerHeight * 0.22, 140);
      var best = null;
      for (var i = 0; i < verses.length; i++) {
        var rect = verses[i].getBoundingClientRect();
        if (rect.bottom > readingLine) { best = verses[i]; break; }
      }
      if (!best) best = verses[verses.length - 1];
      var line = toNonNegativeInt(best.getAttribute('data-line'));
      return line >= 0 ? line : null;
    }
    function persist(line) {
      if (line === null || line < 0) return;
      saveReadingEntry({
        bookSlug: bookSlug,
        bookName: bookName,
        chapter: chapter,
        line: line,
        path: path,
        ts: Date.now()
      });
    }

    // Restore: hash #v-N takes priority; otherwise same-path saved progress.
    var targetEl = null;
    var m = /^#v-(\d+)$/.exec(location.hash || '');
    if (m) {
      var hashEl = verseByLine(parseInt(m[1], 10));
      if (hashEl) { targetEl = hashEl; }
    }
    if (!targetEl) {
      var prog = getProgress();
      if (prog && prog.path === path) {
        var progEl = verseByLine(prog.line);
        if (progEl) targetEl = progEl;
      }
    }
    if (targetEl) {
      markTarget(targetEl);
      currentLine = toNonNegativeInt(targetEl.getAttribute('data-line'));
      try {
        targetEl.scrollIntoView({ block: 'center' });
      } catch (e) {
        try { targetEl.scrollIntoView(); } catch (e2) {}
      }
    }

    // Save initial position after 500ms.
    setTimeout(function () {
      if (currentLine === null) currentLine = computeCurrentLine();
      persist(currentLine);
      initialDone = true;
    }, 500);

    function onScroll() {
      if (!initialDone) return;
      if (scrollTimer) return;
      scrollTimer = setTimeout(function () {
        scrollTimer = null;
        var line = computeCurrentLine();
        if (line !== null) {
          currentLine = line;
          persist(line);
        }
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

  /* ---------- Keyboard chapter navigation ---------- */
  function initKeyboardNav() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    document.addEventListener('keydown', function (e) {
      if (e.defaultPrevented) return;
      if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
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

  /* ---------- AI panel ---------- */
  function initAI() {
    var root = document.querySelector('main[data-book-slug][data-chapter]');
    if (!root) return;
    var panel = document.getElementById('ai-panel');
    if (!panel) return;
    var buttons = toArray(document.querySelectorAll('.ai-btn[data-ai-function]'));
    if (!buttons.length) return;

    var closeBtn = document.getElementById('ai-close');
    var titleEl = document.getElementById('ai-panel-title');
    var statusEl = document.getElementById('ai-status');
    var statusText = document.getElementById('ai-status-text');
    var contentEl = document.getElementById('ai-content');
    var pendingEl = document.getElementById('ai-pending');
    var errorEl = document.getElementById('ai-error');
    var regenBtn = panel.querySelector('.ai-regenerate');

    var bookId = parseInt(root.getAttribute('data-book-id'), 10);
    var chapter = parseInt(root.getAttribute('data-chapter'), 10);

    var controller = null;
    var requestSeq = 0;
    var lastFn = null;
    var lastLabel = '';
    var lastTrigger = null;

    function isAbortError(err) {
      return !!err && (err.name === 'AbortError' || err.code === 20);
    }
    function setStatus(msg) {
      if (statusText) statusText.textContent = msg;
      if (statusEl) statusEl.hidden = false;
    }
    function hideStatus() {
      if (statusEl) statusEl.hidden = true;
    }
    function hideError() {
      if (errorEl) { errorEl.hidden = true; errorEl.textContent = ''; }
    }
    function showError(msg) {
      if (errorEl) {
        errorEl.textContent = msg || '生成失败，请稍后再试。';
        errorEl.hidden = false;
      }
    }
    function resetView() {
      hideError();
      hideStatus();
      if (contentEl) { contentEl.hidden = true; contentEl.innerHTML = ''; }
      if (pendingEl) { pendingEl.hidden = true; pendingEl.textContent = ''; }
      if (regenBtn) regenBtn.hidden = true;
    }
    function finishDone(html) {
      hideStatus();
      hideError();
      if (pendingEl) pendingEl.hidden = true;
      if (contentEl) {
        contentEl.innerHTML = typeof html === 'string' ? html : '';
        contentEl.hidden = false;
      }
      if (regenBtn && lastFn) regenBtn.hidden = false;
      controller = null;
    }
    function finishError(msg) {
      hideStatus();
      if (pendingEl) pendingEl.hidden = true;
      showError(msg);
      if (regenBtn && lastFn) regenBtn.hidden = false;
      controller = null;
    }

    function openPanel(trigger) {
      if (trigger) lastTrigger = trigger;
      panel.hidden = false;
      try {
        panel.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
      } catch (e) {
        try { panel.scrollIntoView(); } catch (e2) {}
      }
      if (closeBtn) {
        try { closeBtn.focus({ preventScroll: true }); } catch (e) { try { closeBtn.focus(); } catch (e2) {} }
      }
    }
    function closePanel() {
      if (controller) {
        try { controller.abort(); } catch (e) {}
        controller = null;
      }
      requestSeq++;
      panel.hidden = true;
      hideStatus();
      if (lastTrigger && typeof lastTrigger.focus === 'function') {
        try { lastTrigger.focus(); } catch (e) {}
      }
    }

    function readErrorResponse(res) {
      function fallback() {
        return res.status === 429 ? '请求过于频繁，请稍后再试。' : '请求失败（HTTP ' + res.status + '），请稍后再试。';
      }
      return res.text().then(function (text) {
        var msg = '';
        if (text) {
          try {
            var data = JSON.parse(text);
            if (data && typeof data === 'object') {
              msg = data.error || data.message || data.msg || '';
            }
          } catch (e) {}
        }
        if (typeof msg === 'string' && msg.trim()) return msg.trim();
        return fallback();
      }).catch(fallback);
    }

    function handleJSON(data) {
      if (!data || typeof data !== 'object') {
        finishError('响应格式异常，请稍后重试。');
        return;
      }
      if (data.ok === false || (data.error && typeof data.html !== 'string')) {
        finishError(String(data.error || data.message || '生成失败，请稍后再试。'));
        return;
      }
      var html = typeof data.html === 'string' ? data.html : '';
      if (data.ok === true || typeof data.html === 'string') {
        finishDone(html);
      } else {
        finishError(String(data.message || data.error || '生成失败，请稍后再试。'));
      }
    }

    function consumeStream(res, seq) {
      var reader = res.body.getReader();
      var decoder = new TextDecoder('utf-8');
      var buffer = '';
      var eventName = '';
      var dataLines = [];
      var pendingText = '';
      var liveHtml = false;
      var finished = false;

      function dispatch() {
        var ev = (eventName || '').trim();
        var raw = dataLines.join('\n');
        eventName = '';
        dataLines = [];
        if (!raw || seq !== requestSeq) return;
        var data;
        try { data = JSON.parse(raw); } catch (e) { return; }
        if (!ev) {
          if (data && typeof data.html === 'string') ev = 'done';
          else if (data && typeof data.text === 'string') ev = 'delta';
          else if (data && (data.message || data.error)) ev = 'error';
        }
        if (ev === 'html') {
          // Server-rendered, sanitized snapshot of the partial answer.
          var html = data && typeof data.html === 'string' ? data.html : '';
          if (html) {
            liveHtml = true;
            pendingText = '';
            if (pendingEl) { pendingEl.hidden = true; pendingEl.textContent = ''; }
            if (contentEl) {
              var keepTop = contentEl.scrollTop;
              var atBottom = contentEl.scrollHeight - contentEl.scrollTop - contentEl.clientHeight < 80;
              contentEl.innerHTML = html;
              contentEl.hidden = false;
              if (atBottom) contentEl.scrollTop = contentEl.scrollHeight;
              else contentEl.scrollTop = keepTop;
            }
          }
        } else if (ev === 'delta') {
          if (liveHtml) return;
          var text = data && typeof data.text === 'string' ? data.text : '';
          if (text) {
            pendingText += text;
            if (pendingEl) { pendingEl.textContent = pendingText; pendingEl.hidden = false; }
            if (contentEl) contentEl.hidden = true;
          }
        } else if (ev === 'done') {
          finished = true;
          finishDone(data && typeof data.html === 'string' ? data.html : '');
        } else if (ev === 'error') {
          finished = true;
          var msg = data && (data.message || data.error) ? String(data.message || data.error) : '生成失败，请稍后再试。';
          finishError(msg);
        }
      }

      function processLine(line) {
        if (line.charAt(line.length - 1) === '\r') line = line.slice(0, -1);
        if (line === '') { dispatch(); return; }
        if (line.charAt(0) === ':') return;
        var idx = line.indexOf(':');
        var field = idx === -1 ? line : line.slice(0, idx);
        var value = idx === -1 ? '' : line.slice(idx + 1);
        if (value.charAt(0) === ' ') value = value.slice(1);
        if (field === 'event') eventName = value;
        else if (field === 'data') dataLines.push(value);
      }

      function pump() {
        return reader.read().then(function (result) {
          if (seq !== requestSeq) {
            try { reader.cancel(); } catch (e) {}
            return;
          }
          if (result.done) {
            buffer += decoder.decode();
            var tail = buffer.split('\n');
            for (var i = 0; i < tail.length && !finished; i++) processLine(tail[i]);
            buffer = '';
            if (!finished) dispatch();
            if (!finished) finishError('连接中断，请重试。');
            return;
          }
          buffer += decoder.decode(result.value, { stream: true });
          var nl;
          while ((nl = buffer.indexOf('\n')) !== -1) {
            var line = buffer.slice(0, nl);
            buffer = buffer.slice(nl + 1);
            processLine(line);
            if (finished) break;
          }
          if (finished) {
            try { reader.cancel(); } catch (e) {}
            return;
          }
          return pump();
        });
      }

      return pump().catch(function (err) {
        if (seq !== requestSeq || isAbortError(err)) return;
        if (!finished) finishError('网络中断，请检查连接后重试。');
      });
    }

    function generate(force) {
      if (!lastFn) return;
      if (controller) {
        try { controller.abort(); } catch (e) {}
        controller = null;
      }
      var seq = ++requestSeq;
      var ctrl = typeof AbortController !== 'undefined' ? new AbortController() : null;
      controller = ctrl;

      resetView();
      if (titleEl) titleEl.textContent = lastLabel || 'AI 读经辅助';
      setStatus('正在生成…');

      if (!bookId || !chapter) {
        finishError('章节信息缺失，无法生成内容。');
        return;
      }
      if (typeof window.fetch !== 'function') {
        finishError('当前浏览器不支持 AI 生成，请升级浏览器后重试。');
        return;
      }

      var useStream = typeof window.ReadableStream !== 'undefined' && typeof window.TextDecoder === 'function';
      var payload = {
        book_id: bookId,
        chapter: chapter,
        function_type: lastFn,
        stream: useStream,
        lang: 'zh',
        force: !!force
      };
      var headers = {
        'Content-Type': 'application/json',
        'Accept': useStream ? 'text/event-stream' : 'application/json'
      };
      var options = {
        method: 'POST',
        headers: headers,
        body: JSON.stringify(payload),
        credentials: 'same-origin'
      };
      if (ctrl) options.signal = ctrl.signal;

      window.fetch('/api/ai/generate', options).then(function (res) {
        if (seq !== requestSeq) return;
        if (!res.ok) {
          return readErrorResponse(res).then(function (msg) {
            if (seq !== requestSeq) return;
            finishError(msg);
          });
        }
        var ct = (res.headers.get('content-type') || '').toLowerCase();
        if (!useStream || ct.indexOf('application/json') !== -1) {
          return res.json().then(function (data) {
            if (seq !== requestSeq) return;
            handleJSON(data);
          }).catch(function (err) {
            if (seq !== requestSeq || isAbortError(err)) return;
            finishError('解析响应失败，请稍后重试。');
          });
        }
        return consumeStream(res, seq);
      }).catch(function (err) {
        if (seq !== requestSeq || isAbortError(err)) return;
        finishError('网络错误，请检查连接后重试。');
      });
    }

    buttons.forEach(function (btn) {
      btn.addEventListener('click', function () {
        var fn = btn.getAttribute('data-ai-function');
        if (!fn) return;
        lastFn = fn;
        lastLabel = (btn.textContent || '').trim() || fn;
        openPanel(btn);
        generate(false);
      });
    });

    if (regenBtn) {
      regenBtn.addEventListener('click', function () {
        if (!lastFn) return;
        generate(true);
      });
    }
    if (closeBtn) {
      closeBtn.addEventListener('click', closePanel);
    }
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && !panel.hidden) {
        closePanel();
      }
    });
  }

  function init() {
    initSettings();
    initChapterProgress();
    initHomeReading();
    initRecentPage();
    initKeyboardNav();
    initAI();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
