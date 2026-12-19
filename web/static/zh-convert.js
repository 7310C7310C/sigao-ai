(function () {
  'use strict';
  var chars = {}, phraseIndex = {}, loaded = false, started = false;

  function version() {
    var m = document.querySelector('meta[name="sw-version"]');
    return m ? m.getAttribute('content') || '' : '';
  }
  function reveal() {
    document.documentElement.setAttribute('data-script-ready', '1');
  }
  function convertString(input) {
    if (!loaded || !input || (input.indexOf('\n') !== -1 && input.length > 5000)) return input;
    var out = '';
    for (var i = 0; i < input.length;) {
      var code = input.charCodeAt(i);
      var ch = input.charAt(i);
      if (code >= 0xD800 && code <= 0xDBFF && i + 1 < input.length) ch += input.charAt(i + 1);
      var list = phraseIndex[ch];
      var matched = false;
      if (list) {
        var offset = i + ch.length;
        for (var j = 0; j < list.length; j += 2) {
          var suffix = list[j];
          if (input.startsWith(suffix, offset)) {
            out += list[j + 1];
            i = offset + suffix.length;
            matched = true;
            break;
          }
        }
      }
      if (matched) continue;
      var mapped = chars[ch];
      out += mapped === undefined ? ch : mapped;
      i += ch.length;
    }
    return out;
  }
  function skipParent(el) {
    for (var e = el; e && e.nodeType === 1; e = e.parentElement) {
      var tag = (e.tagName || '').toUpperCase();
      if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'NOSCRIPT' || tag === 'TEXTAREA' || tag === 'CODE' || tag === 'PRE' || e.getAttribute('data-no-s2t') === '1') return true;
    }
    return false;
  }
  function convertText(node) {
    if (!node || node.nodeType !== 3 || !node.nodeValue || skipParent(node.parentElement)) return;
    if (node.__sigaoS2T === node.nodeValue) return;
    var out = convertString(node.nodeValue);
    if (out !== node.nodeValue) {
      node.__sigaoS2T = out;
      node.nodeValue = out;
    }
  }
  function convertAttrs(el) {
    if (!el || el.nodeType !== 1 || skipParent(el)) return;
    var marked = el.__sigaoS2TAttrs || (el.__sigaoS2TAttrs = {});
    var attrs = ['placeholder', 'title', 'aria-label', 'alt'];
    for (var i = 0; i < attrs.length; i++) {
      var name = attrs[i], value = el.getAttribute(name);
      if (!value || marked[name] === value) continue;
      var out = convertString(value);
      marked[name] = out;
      if (out !== value) el.setAttribute(name, out);
    }
  }
  function convertNode(node) {
    if (!node) return;
    if (node.nodeType === 3) { convertText(node); return; }
    if (node.nodeType !== 1) return;
    convertAttrs(node);
    var walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, null);
    var cur;
    while ((cur = walker.nextNode())) {
      if (cur.nodeType === 3) convertText(cur);
      else if (cur.nodeType === 1) convertAttrs(cur);
    }
  }
  function convertDocument() {
    if (!loaded) return;
    if (document.title) {
      var t = convertString(document.title);
      if (t !== document.title) document.title = t;
    }
    if (document.body) convertNode(document.body);
    reveal();
    observe();
  }
  function observe() {
    if (!window.MutationObserver || !document.body) return;
    var obs = new MutationObserver(function (mutations) {
      if (!loaded) return;
      for (var i = 0; i < mutations.length; i++) {
        var m = mutations[i];
        if (m.type === 'childList') {
          for (var j = 0; j < m.addedNodes.length; j++) convertNode(m.addedNodes[j]);
        } else if (m.type === 'characterData') {
          convertText(m.target);
        } else if (m.type === 'attributes') {
          convertAttrs(m.target);
        }
      }
    });
    obs.observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['placeholder', 'title', 'aria-label', 'alt'] });
  }
  function applyDict(data) {
    if (!data || typeof data !== 'object' || !data.c || typeof data.c !== 'object') throw new Error('dict');
    chars = data.c;
    phraseIndex = data.p && typeof data.p === 'object' ? data.p : {};
    loaded = true;
    convertDocument();
  }
  function start() {
    if (started) return;
    started = true;
    var dictPromise = window.__sigaoZhDict;
    if (dictPromise) {
      dictPromise.then(function (data) {
        applyDict(data);
      }).catch(function () {
        loaded = false; chars = {}; phraseIndex = {};
        reveal();
      });
      return;
    }
    fetch('/assets/zh-s2t.json?v=' + encodeURIComponent(version()), { credentials: 'same-origin' }).then(function (res) {
      if (!res || !res.ok) throw new Error('dict');
      return res.json();
    }).then(applyDict).catch(function () {
      loaded = false; chars = {}; phraseIndex = {};
      reveal();
    });
  }
  window.SigaoZhConvert = {
    convertString: convertString,
    convertNode: convertNode,
    isReady: function () { return loaded; }
  };
  start();
})();
