(function () {
  'use strict';

  var AI_CSS = ".ai-panel{position:fixed;left:0;right:0;bottom:0;z-index:80;display:flex;flex-direction:column;max-height:80vh;overscroll-behavior:contain;background:var(--card);border-top:1px solid var(--line);border-radius:18px 18px 0 0;box-shadow:var(--shadow-lg);opacity:0;transform:translateY(12px);transition:opacity .2s ease,transform .2s ease;}\n.ai-panel-head{display:flex;align-items:center;justify-content:space-between;gap:.75rem;padding:.65rem 1rem;border-bottom:1px solid var(--line-soft);}\n.ai-panel-title{margin:0;font-family:var(--serif);font-size:1.08rem;line-height:1.4;}\n.ai-close{flex:none;min-width:44px;min-height:44px;padding:.3rem .7rem;border:1px solid var(--line);border-radius:9px;background:transparent;color:var(--ink);font:inherit;font-size:.82rem;cursor:pointer;transition:background-color .16s ease,border-color .16s ease,color .16s ease;}\n.ai-close:hover{border-color:var(--accent-text);color:var(--accent-text);}\n.ai-panel-body{flex:1;min-height:0;overflow-y:auto;overscroll-behavior:contain;-webkit-overflow-scrolling:touch;padding:.9rem 1rem;}\n.ai-panel-foot{display:flex;justify-content:flex-end;gap:.5rem;padding:.6rem 1rem calc(.7rem + env(safe-area-inset-bottom));border-top:1px solid var(--line-soft);}\n.ai-status{display:flex;align-items:center;gap:.5rem;padding:.25rem 0;color:var(--muted);font-size:.86rem;}\n.loading-dots{display:inline-flex;align-items:center;gap:4px;}\n.loading-dots span{width:6px;height:6px;border-radius:50%;background:var(--accent-text);animation:dotpulse 1.2s infinite ease-in-out;}\n.loading-dots span:nth-child(2){animation-delay:.2s;}\n.loading-dots span:nth-child(3){animation-delay:.4s;}\n@keyframes dotpulse{0%,80%,100%{opacity:.25;transform:scale(.85);}\n40%{opacity:1;transform:scale(1);}\n}\n.ai-error{margin:0 0 .6rem;padding:.65rem .8rem;border:1px solid var(--line);border-left:3px solid var(--danger);border-radius:10px;background:var(--danger-soft);color:var(--danger);font-size:.86rem;}\n.ai-pending{font-family:var(--serif);font-size:.96rem;line-height:1.85;white-space:pre-wrap;overflow-wrap:anywhere;color:var(--ink-soft);}\n.ai-content,.prose{font-family:var(--serif);font-size:.98rem;line-height:1.85;overflow-wrap:anywhere;}\n.ai-content > :first-child,.prose > :first-child{margin-top:0;}\n.ai-content > :last-child,.prose > :last-child{margin-bottom:0;}\n.ai-content p,.prose p{margin:.7em 0;}.ai-content .ai-disclaimer,.prose .ai-disclaimer{margin:0 0 .9rem;padding:.4rem .65rem;border-left:2px solid var(--line);border-radius:0 8px 8px 0;background:var(--paper-soft);font-family:var(--sans);font-size:.78rem;line-height:1.65;color:var(--muted);}\n.ai-content h1,.ai-content h2,.ai-content h3,.ai-content h4,.prose h1,.prose h2,.prose h3,.prose h4{margin:1.1em 0 .45em;font-family:var(--serif);line-height:1.4;color:var(--ink);}\n.ai-content h2,.prose h2{font-size:1.12rem;}\n.ai-content h3,.prose h3{font-size:1.02rem;}\n.ai-content ul,.ai-content ol,.prose ul,.prose ol{margin:.6em 0;padding-left:1.4em;}\n.ai-content li,.prose li{margin:.25em 0;}\n.ai-content blockquote,.prose blockquote{margin:.8em 0;padding:.55rem .85rem;border-left:3px solid var(--gold);background:var(--paper-soft);border-radius:0 8px 8px 0;color:var(--ink-soft);}\n.ai-content a,.prose a{color:var(--accent-text);word-break:break-word;}\n.ai-content strong,.prose strong{color:var(--ink);}\n.ai-content hr,.prose hr{border:0;border-top:1px solid var(--line);margin:1.2em 0;}\n.ai-content code,.prose code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.85em;background:var(--paper-soft);padding:.1em .3em;border-radius:4px;}\n.ai-content pre,.prose pre{overflow-x:auto;padding:.7rem;background:var(--paper-soft);border-radius:8px;font-size:.82rem;line-height:1.6;}\n.ai-content pre code,.prose pre code{background:transparent;padding:0;}\n.ai-content table,.prose table{width:100%;border-collapse:collapse;font-family:var(--sans);font-size:.82rem;margin:.8em 0;}\n.ai-content th,.ai-content td,.prose th,.prose td{border:1px solid var(--line);padding:.35rem .5rem;text-align:left;vertical-align:top;}\n@media (min-width:960px){.ai-panel{left:auto;right:1.25rem;top:5.1rem;bottom:1.25rem;width:26rem;max-height:none;border:1px solid var(--line);border-radius:16px;box-shadow:var(--shadow-lg);}\n.ai-panel-foot{padding-bottom:.7rem;}\n}\n.ai-content .ai-refs{margin-top:1.2rem;padding-top:.75rem;border-top:1px solid var(--line);font-family:var(--sans);font-size:.84rem;line-height:1.7;color:var(--ink-soft)}\n.ai-content .ai-refs h4{margin:0 0 .4rem;font-family:var(--sans);font-size:.86rem;color:var(--ink)}\n.ai-content .ai-refs ol{margin:0;padding-left:1.4em}\n.ai-content .ai-refs li{margin:.25rem 0}.ai-content .ai-refs details{margin-top:.55rem}.ai-content .ai-refs summary{cursor:pointer;color:var(--accent-text);font-size:.84rem}.ai-content .ai-refs details ol{margin-top:.4rem}\n.ai-content .ref a{text-decoration:none;font-size:.72em;padding:0 .1em}\n.ai-citation-note{margin:.65rem 0 0;padding:.45rem .65rem;border-left:2px solid var(--line);border-radius:0 8px 8px 0;background:var(--paper-soft);color:var(--muted);font-size:.82rem;line-height:1.6;}\n.ai-panel-body:focus,.ai-content:focus{outline:none;}\n.ai-panel.is-open{opacity:1;transform:none;}";

  function injectAICSS() {
    if (document.getElementById('sigao-ai-css')) return;
    var style = document.createElement('style');
    style.id = 'sigao-ai-css';
    style.textContent = AI_CSS;
    document.head.appendChild(style);
  }

  function toArray(list) {
    return Array.prototype.slice.call(list || []);
  }

  function prefersReducedMotion() {
    try {
      return !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    } catch (e) {
      return false;
    }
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
    var bodyEl = panel.querySelector('.ai-panel-body');
    var statusEl = document.getElementById('ai-status');
    var statusText = document.getElementById('ai-status-text');
    var contentEl = document.getElementById('ai-content');
    var pendingEl = document.getElementById('ai-pending');
    var errorEl = document.getElementById('ai-error');
    var regenBtn = panel.querySelector('.ai-regenerate');
    var copyBtn = panel.querySelector('.ai-copy');
    var citationNote = document.getElementById('ai-citation-note');

    var bookId = parseInt(root.getAttribute('data-book-id'), 10);
    var chapter = parseInt(root.getAttribute('data-chapter'), 10);

    var controller = null;
    var requestSeq = 0;
    var lastFn = null;
    var lastLabel = '';
    var lastTrigger = null;
    var activeFn = null;
    var resultCache = {};
    var closing = false;
    var closeTimer = null;
    function focusContent() {
      if (panel.hidden || closing) return;
      var target = contentEl && !contentEl.hidden ? contentEl : bodyEl;
      if (!target) return;
      try { target.focus({ preventScroll: true }); } catch (e) { try { target.focus(); } catch (e2) {} }
    }
    function focusContentIfIdle() {
      if (panel.hidden || closing) return;
      var active = document.activeElement;
      if (active === bodyEl || active === panel || active === lastTrigger || active === document.body) {
        focusContent();
      }
    }
    function panelFocusables() {
      return toArray(panel.querySelectorAll('button, a[href], [tabindex]:not([tabindex="-1"])')).filter(function (el) {
        if (!el || el.disabled) return false;
        if (el.hidden || el.getAttribute('aria-hidden') === 'true') return false;
        return !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
      });
    }
    function scrollPanelByKey(key, shiftKey) {
      if (!bodyEl) return false;
      var page = Math.max(Math.round(bodyEl.clientHeight * 0.85), 80);
      var line = Math.max(Math.round(bodyEl.clientHeight * 0.12), 48);
      switch (key) {
        case 'ArrowDown': bodyEl.scrollTop += line; return true;
        case 'ArrowUp': bodyEl.scrollTop -= line; return true;
        case 'PageDown': bodyEl.scrollTop += page; return true;
        case 'PageUp': bodyEl.scrollTop -= page; return true;
        case ' ': bodyEl.scrollTop += shiftKey ? -page : page; return true;
        case 'Home': bodyEl.scrollTop = 0; return true;
        case 'End': bodyEl.scrollTop = bodyEl.scrollHeight; return true;
        default: return false;
      }
    }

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
    function setCitationNote(html, show) {
      if (!citationNote) return;
      citationNote.hidden = !(show && html && html.indexOf('class="ai-refs"') === -1);
    }
    function resetView() {
      hideError();
      hideStatus();
      if (contentEl) { contentEl.hidden = true; contentEl.innerHTML = ''; }
      if (pendingEl) { pendingEl.hidden = true; pendingEl.textContent = ''; }
      if (regenBtn) regenBtn.hidden = true;
      if (copyBtn) { copyBtn.hidden = true; copyBtn.textContent = '复制回答'; }
      setCitationNote('', false);
      focusContent();
    }
    function finishDone(html) {
      hideStatus();
      hideError();
      if (pendingEl) pendingEl.hidden = true;
      var out = typeof html === 'string' ? html : '';
      if (contentEl) {
        contentEl.innerHTML = out;
        contentEl.hidden = false;
      }
      if (regenBtn && lastFn) regenBtn.hidden = false;
      if (copyBtn) copyBtn.hidden = !out;
      if (lastFn && out) resultCache[lastFn] = out;
      setCitationNote(out, !!out);
      activeFn = null;
      focusContentIfIdle();
      controller = null;
    }
    function finishError(msg) {
      hideStatus();
      if (pendingEl) pendingEl.hidden = true;
      showError(msg);
      if (regenBtn && lastFn) regenBtn.hidden = false;
      activeFn = null;
      controller = null;
    }

    function showCached(html) {
      hideStatus();
      hideError();
      if (pendingEl) { pendingEl.hidden = true; pendingEl.textContent = ''; }
      if (contentEl) {
        contentEl.innerHTML = html || '';
        contentEl.hidden = !html;
      }
      if (regenBtn && lastFn) regenBtn.hidden = false;
      if (copyBtn) copyBtn.hidden = !html;
      setCitationNote(html, !!html);
      activeFn = null;
      controller = null;
      focusContent();
    }

    function openPanel(trigger) {
      if (trigger) lastTrigger = trigger;
      if (closeTimer) {
        clearTimeout(closeTimer);
        closeTimer = null;
      }
      closing = false;
      panel.hidden = false;
      panel.setAttribute('aria-hidden', 'false');
      if (window.requestAnimationFrame) {
        window.requestAnimationFrame(function () { if (!panel.hidden) panel.classList.add('is-open'); });
      } else {
        panel.classList.add('is-open');
      }
      focusContent();
    }
    function closePanel() {
      // Deliberately do not abort the active fetch or bump requestSeq:
      // closing the panel must let generation finish in the background.
      if (panel.hidden || closing) return;
      closing = true;
      panel.classList.remove('is-open');
      panel.setAttribute('aria-hidden', 'true');
      if (lastTrigger && typeof lastTrigger.focus === 'function') {
        // Keep the reading viewport: focus restoration must not scroll the page
        // back to the AI button while the user was reading the original text.
        try { lastTrigger.focus({ preventScroll: true }); }
        catch (e) { try { lastTrigger.focus(); } catch (e2) {} }
      }
      closeTimer = setTimeout(function () {
        panel.hidden = true;
        closing = false;
        closeTimer = null;
      }, prefersReducedMotion() ? 0 : 180);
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
              focusContentIfIdle();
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
      activeFn = lastFn;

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

    function activate(btn) {
      var fn = btn.getAttribute('data-ai-function');
      if (!fn) return;
      lastFn = fn;
      lastLabel = (btn.textContent || '').trim() || fn;
      if (controller && activeFn === fn) {
        openPanel(btn);
        if (titleEl) titleEl.textContent = lastLabel || 'AI 读经辅助';
        focusContent();
        return;
      }
      if (Object.prototype.hasOwnProperty.call(resultCache, fn)) {
        if (controller) {
          try { controller.abort(); } catch (e) {}
          controller = null;
          requestSeq++;
        }
        openPanel(btn);
        if (titleEl) titleEl.textContent = lastLabel || 'AI 读经辅助';
        showCached(resultCache[fn]);
        return;
      }
      openPanel(btn);
      generate(false);
    }
    window.SigaoAI = { open: activate };

    if (regenBtn) {
      regenBtn.addEventListener('click', function () {
        if (!lastFn) return;
        generate(true);
      });
    }
    if (copyBtn) {
      copyBtn.addEventListener('click', function () {
        if (!contentEl) return;
        var clone = contentEl.cloneNode(true);
        var cleanNodes = clone.querySelectorAll('.ai-disclaimer, .ai-refs, sup.ref, .ref');
        for (var ci = 0; ci < cleanNodes.length; ci++) {
          if (cleanNodes[ci].parentNode) cleanNodes[ci].parentNode.removeChild(cleanNodes[ci]);
        }
        var holder = document.createElement('div');
        holder.style.position = 'fixed';
        holder.style.left = '-9999px';
        holder.style.top = '0';
        holder.style.whiteSpace = 'pre-wrap';
        holder.appendChild(clone);
        document.body.appendChild(holder);
        var text = (holder.innerText || clone.textContent || '');
        document.body.removeChild(holder);
        text = text.replace(/\[\^[0-9]+\]/g, '').split('\n').map(function (line) {
          return line.replace(/[ \t]+$/g, '');
        }).join('\n').replace(/[ \t]+([，。、；：！？）】》])/g, '$1').replace(/([（【《])[ \t]+/g, '$1').replace(/[ \t]{2,}/g, ' ').replace(/\n{3,}/g, '\n\n').replace(/^\s+|\s+$/g, '');
        if (!text) return;
        function done() {
          copyBtn.textContent = '已复制';
          setTimeout(function () { copyBtn.textContent = '复制回答'; }, 1800);
        }
        function fallback() {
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
          if (ok) done();
        }
        if (navigator.clipboard && window.isSecureContext) {
          navigator.clipboard.writeText(text).then(done, fallback);
        } else {
          fallback();
        }
      });
    }
    if (closeBtn) {
      closeBtn.addEventListener('click', closePanel);
    }
    document.addEventListener('keydown', function (e) {
      if (panel.hidden || closing) return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      if (e.key === 'Escape') {
        e.preventDefault();
        closePanel();
        return;
      }
      if (e.key === 'Tab') {
        var items = panelFocusables();
        if (!items.length) { e.preventDefault(); return; }
        var first = items[0];
        var last = items[items.length - 1];
        var active = document.activeElement;
        if (e.shiftKey) {
          if (active === first || active === contentEl || active === bodyEl || !panel.contains(active)) {
            e.preventDefault();
            try { last.focus(); } catch (err) {}
          }
        } else {
          if (active === last || active === contentEl || active === bodyEl || !panel.contains(active)) {
            e.preventDefault();
            try { first.focus(); } catch (err) {}
          }
        }
        return;
      }
      var target = e.target;
      var tag = target && target.tagName ? target.tagName.toUpperCase() : '';
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (target && target.isContentEditable)) return;
      if (e.key === ' ' && tag === 'BUTTON') return;
      if (scrollPanelByKey(e.key, e.shiftKey)) e.preventDefault();
    });
  }

  function init() {
    injectAICSS();
    initAI();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
