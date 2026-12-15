(function () {
  'use strict';

  function toArray(list) {
    return Array.prototype.slice.call(list || []);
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
    initAI();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
