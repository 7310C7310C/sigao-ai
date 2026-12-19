(function () {
  'use strict';
  var PER_PAGE = 50;
  var MAX_QUERY_RUNES = 100;
  var MAX_TERMS = 10;

  function init() {
    var page = document.getElementById('offline-search-page');
    if (!page) return;
    var indexURL = page.getAttribute('data-index-url') || '';
    var form = document.getElementById('offline-search-form');
    var qInput = document.getElementById('search-q');
    var testSel = document.getElementById('search-testament');
    var bookSel = document.getElementById('search-book');
    var resetLink = document.getElementById('offline-search-reset');
    var results = document.getElementById('offline-search-results');
    if (!form || !qInput || !testSel || !bookSel || !results) return;

    var books = [];
    var verses = [];
    var t2sChars = {};
    var t2sPhrases = {};
    var maxPhrase = 0;
    var indexLoaded = false;
    var indexLoading = false;
    var params = new URLSearchParams(location.search);
    var rawQ = trim(params.get('q') || '');
    var qRunes = Array.from(rawQ);
    if (qRunes.length > MAX_QUERY_RUNES) rawQ = qRunes.slice(0, MAX_QUERY_RUNES).join('');
    var testamentParam = params.get('testament');
    var bookParam = params.get('book');
    var testament = normalizeTestament(testamentParam || '');
    var book = trim(bookParam || '');
    if (!rawQ && testamentParam == null && bookParam == null) {
      try {
        var savedFilters = JSON.parse(localStorage.getItem('sigao.searchFilters') || 'null');
        if (savedFilters && typeof savedFilters === 'object') {
          testament = normalizeTestament(savedFilters.testament || '');
          book = trim(savedFilters.book || '');
        }
      } catch (e) {}
    }
    var pageNum = positiveInt(params.get('page') || '') || 1;
    if (rawQ && location.pathname !== '/search' && navigator.onLine !== false) {
      // Online cold `?q=` visits use the fast server-rendered search page;
      // offline navigation to /search (SW offline shell) keeps local search.
      location.replace('/search' + location.search + location.hash);
      return;
    }
    if (resetLink) resetLink.addEventListener('click', function () {
      try { localStorage.removeItem('sigao.searchFilters'); } catch (e) {}
    });
    qInput.value = rawQ;

    function trim(s) {
      return String(s == null ? '' : s).trim();
    }
    function positiveInt(value) {
      var n = parseInt(value, 10);
      return isFinite(n) && n > 0 ? Math.floor(n) : 0;
    }
    function normalizeTestament(value) {
      value = trim(value);
      return (value === '旧约' || value === '新约') ? value : '';
    }
    function clampQuery(value) {
      var q = trim(value);
      var runes = Array.from(q);
      if (runes.length > MAX_QUERY_RUNES) q = runes.slice(0, MAX_QUERY_RUNES).join('');
      return q;
    }
    function syncQuery() {
      rawQ = clampQuery(qInput.value);
      qInput.value = rawQ;
    }
    function saveFilters() {
      try { localStorage.setItem('sigao.searchFilters', JSON.stringify({ testament: testament, book: book })); } catch (e) {}
    }
    function updateURL() {
      if (!window.history || typeof window.history.replaceState !== 'function') return;
      var target = buildURL(rawQ, testament, book, 1);
      if (location.pathname !== '/search') target = location.pathname + target.slice('/search'.length);
      try { window.history.replaceState(null, '', target + location.hash); } catch (e) {}
    }
    function updateReset() {
      if (!resetLink) return;
      resetLink.href = rawQ ? buildURL(rawQ, '', '', 1) : '/search';
      resetLink.hidden = !(testament || book);
    }
    function applyFilters() {
      pageNum = 1;
      updateReset();
      if (rawQ) {
        if (indexLoaded) runSearch();
        else loadIndex();
      } else if ((testament || book) && !indexLoaded) {
        loadIndex();
      } else {
        renderEmptyStart();
      }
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
    function showLoading(title, message) {
      clearNode(results);
      var box = create('div', 'empty-state');
      box.appendChild(create('p', 'empty-title', title));
      box.appendChild(create('p', '', message || ''));
      results.appendChild(box);
    }
    function showIndexError() {
      clearNode(results);
      var box = create('div', 'empty-state');
      box.appendChild(create('p', 'empty-title', '离线搜索尚未准备好'));
      box.appendChild(create('p', '', '尚未找到全站离线搜索索引。请联网后在离线阅读页下载全站离线包。'));
      var p = create('p', '');
      var a = create('a', 'btn btn-ghost', '前往离线阅读');
      a.href = '/offline/';
      p.appendChild(a);
      box.appendChild(p);
      var homeP = create('p', '');
      var home = create('a', 'btn btn-ghost', '返回首页');
      home.href = '/';
      homeP.appendChild(home);
      box.appendChild(homeP);
      results.appendChild(box);
    }
    function convertT2S(input) {
      var runes = Array.from(input);
      var out = '';
      for (var i = 0; i < runes.length;) {
        var matched = false;
        var maxLen = Math.min(maxPhrase, runes.length - i);
        for (var n = maxLen; n >= 2; n--) {
          var key = runes.slice(i, i + n).join('');
          if (Object.prototype.hasOwnProperty.call(t2sPhrases, key)) {
            out += t2sPhrases[key];
            i += n;
            matched = true;
            break;
          }
        }
        if (matched) continue;
        var ch = runes[i];
        if (Object.prototype.hasOwnProperty.call(t2sChars, ch)) out += t2sChars[ch];
        else out += ch;
        i++;
      }
      return out;
    }
    function buildURL(q, tes, bk, pg) {
      var parts = [];
      if (q) parts.push('q=' + encodeURIComponent(q));
      if (tes) parts.push('testament=' + encodeURIComponent(tes));
      if (bk) parts.push('book=' + encodeURIComponent(bk));
      if (pg > 1) parts.push('page=' + String(pg));
      return '/search' + (parts.length ? '?' + parts.join('&') : '');
    }
    function populateBookOptions(selectedTestament, selectedBook) {
      clearNode(bookSel);
      var all = create('option', '', '全部书卷');
      all.value = '';
      bookSel.appendChild(all);
      var valid = false;
      for (var i = 0; i < books.length; i++) {
        var b = books[i];
        if (selectedTestament && b[2] !== selectedTestament) continue;
        var opt = create('option', '', b[1]);
        opt.value = b[0];
        if (b[0] === selectedBook) {
          opt.selected = true;
          valid = true;
        }
        bookSel.appendChild(opt);
      }
      if (!valid) {
        book = '';
        bookSel.value = '';
      } else {
        bookSel.value = selectedBook;
      }
    }
    function snippetText(text, terms) {
      var runes = Array.from(text);
      if (runes.length <= 96) return text;
      var lower = text.toLowerCase();
      var first = -1;
      for (var i = 0; i < terms.length; i++) {
        var pos = lower.indexOf(terms[i]);
        if (pos !== -1) {
          var charPos = Array.from(text.slice(0, pos)).length;
          if (first === -1 || charPos < first) first = charPos;
        }
      }
      if (first < 0) first = 0;
      var start = Math.max(0, first - 30);
      var end = Math.min(runes.length, start + 96);
      if (end - start < 96) start = Math.max(0, end - 96);
      return (start > 0 ? '…' : '') + runes.slice(start, end).join('') + (end < runes.length ? '…' : '');
    }
    function appendHighlighted(parent, text, terms) {
      if (!terms.length) {
        parent.appendChild(document.createTextNode(text));
        return;
      }
      var lower = text.toLowerCase();
      var intervals = [];
      for (var t = 0; t < terms.length; t++) {
        var term = terms[t];
        if (!term) continue;
        var at = 0;
        while (true) {
          var pos = lower.indexOf(term, at);
          if (pos < 0) break;
          intervals.push([pos, pos + term.length]);
          at = pos + term.length;
        }
      }
      if (!intervals.length) {
        parent.appendChild(document.createTextNode(text));
        return;
      }
      intervals.sort(function (a, b) {
        if (a[0] !== b[0]) return a[0] - b[0];
        return a[1] - b[1];
      });
      var merged = [];
      for (var i = 0; i < intervals.length; i++) {
        var iv = intervals[i];
        if (!merged.length || iv[0] > merged[merged.length - 1][1]) {
          merged.push([iv[0], iv[1]]);
        } else if (iv[1] > merged[merged.length - 1][1]) {
          merged[merged.length - 1][1] = iv[1];
        }
      }
      var cursor = 0;
      for (var m = 0; m < merged.length; m++) {
        var start = merged[m][0];
        var end = merged[m][1];
        if (start > cursor) parent.appendChild(document.createTextNode(text.slice(cursor, start)));
        parent.appendChild(create('mark', '', text.slice(start, end)));
        cursor = end;
      }
      if (cursor < text.length) parent.appendChild(document.createTextNode(text.slice(cursor)));
    }
    function renderEmptyStart() {
      clearNode(results);
      var box = create('div', 'empty-state');
      box.appendChild(create('p', 'empty-title', '开始搜索'));
      box.appendChild(create('p', '', '请输入书卷名称或经文中的关键词，例如「玛窦」「宽恕」「祈祷」。'));
      var p = create('p', '');
      var a = create('a', 'btn btn-ghost', '返回首页');
      a.href = '/';
      p.appendChild(a);
      box.appendChild(p);
      results.appendChild(box);
      updateReset();
    }
    function renderNoResults(q) {
      clearNode(results);
      var box = create('div', 'empty-state');
      box.appendChild(create('p', 'empty-title', '没有找到结果'));
      box.appendChild(create('p', '', '没有找到与「' + q + '」相关的结果，请尝试更换关键词或减少字数。'));
      var p = create('p', '');
      var a = create('a', 'btn btn-ghost', '返回首页');
      a.href = '/';
      p.appendChild(a);
      box.appendChild(p);
      results.appendChild(box);
    }
    function renderPagination(currentPage, totalPages, total, q, tes, bk) {
      if (!(currentPage > 1 || currentPage < totalPages)) return null;
      var nav = create('nav', 'pagination');
      nav.setAttribute('aria-label', '搜索结果分页');
      if (currentPage > 1) {
        var prev = create('a', 'btn btn-ghost', '← 上一页');
        prev.href = buildURL(q, tes, bk, currentPage - 1);
        prev.rel = 'prev';
        nav.appendChild(prev);
      } else {
        nav.appendChild(create('span', 'btn btn-ghost disabled', '← 上一页'));
      }
      nav.appendChild(create('span', 'page-info', '第 ' + currentPage + ' / ' + totalPages + ' 页 · 共 ' + total + ' 条'));
      if (currentPage < totalPages) {
        var next = create('a', 'btn btn-ghost', '下一页 →');
        next.href = buildURL(q, tes, bk, currentPage + 1);
        next.rel = 'next';
        nav.appendChild(next);
      } else {
        nav.appendChild(create('span', 'btn btn-ghost disabled', '下一页 →'));
      }
      return nav;
    }
    function runSearch() {
      var q = rawQ;
      testSel.value = testament;
      if (!q) {
        renderEmptyStart();
        return;
      }
      updateReset();
      var normalized = trim(convertT2S(q));
      var fields = normalized ? normalized.split(/\s+/) : [];
      var terms = [];
      var seen = {};
      for (var i = 0; i < fields.length; i++) {
        var term = fields[i].toLowerCase();
        if (!term || seen[term]) continue;
        seen[term] = true;
        terms.push(term);
      }
      if (!fields.length || fields.length > MAX_TERMS || !terms.length) {
        renderNoResults(q);
        return;
      }
      var qLower = normalized.toLowerCase();
      var bookHits = [];
      for (var bi = 0; bi < books.length; bi++) {
        var b = books[bi];
        if (book && b[0] !== book) continue;
        if (testament && b[2] !== testament) continue;
        if (b[1].toLowerCase().indexOf(qLower) !== -1) {
          bookHits.push(b);
        }
      }
      var needsLower = false;
      for (var ti = 0; ti < terms.length; ti++) {
        if (/[a-z]/.test(terms[ti])) {
          needsLower = true;
          break;
        }
      }
      var matched = [];
      for (var vi = 0; vi < verses.length; vi++) {
        var v = verses[vi];
        var vb = books[v[0]];
        if (!vb) continue;
        if (testament && vb[2] !== testament) continue;
        if (book && vb[0] !== book) continue;
        var text = v[4];
        var hay = needsLower ? text.toLowerCase() : text;
        var ok = true;
        for (var k = 0; k < terms.length; k++) {
          if (hay.indexOf(terms[k]) === -1) {
            ok = false;
            break;
          }
        }
        if (ok) matched.push(v);
      }
      var rankQuery = normalized.toLowerCase();
      var joinedTerms = terms.join('');
      if ((rankQuery || joinedTerms) && matched.length > 1) {
        var ranked = matched.map(function (v, idx) {
          var low = v[4].toLowerCase();
          var exact = (rankQuery && low.indexOf(rankQuery) !== -1) || (joinedTerms && low.indexOf(joinedTerms) !== -1);
          return { v: v, idx: idx, exact: !!exact };
        });
        ranked.sort(function (a, b) { if (a.exact !== b.exact) return a.exact ? -1 : 1; return a.idx - b.idx; });
        matched = ranked.map(function (r) { return r.v; });
      }
      var total = matched.length;
      if (!total && !bookHits.length) {
        renderNoResults(q);
        return;
      }
      var totalPages = total > 0 ? Math.ceil(total / PER_PAGE) : 0;
      var current = pageNum;
      if (total > 0) {
        if (current > totalPages) current = totalPages;
        if (current < 1) current = 1;
      } else {
        current = 1;
      }
      clearNode(results);
      var summaryText;
      if (total > 0) {
        summaryText = '共找到 ' + total + ' 条经文结果（关键词：' + q + '）';
      } else {
        summaryText = '找到相关书卷（关键词：' + q + '）';
      }
      var summary = create('p', 'search-summary', summaryText);
      summary.setAttribute('role', 'status');
      results.appendChild(summary);
      if (bookHits.length) {
        var sec = create('section', 'result-section');
        sec.setAttribute('aria-labelledby', 'book-results-title');
        var h2 = create('h2', 'section-title', '相关书卷');
        h2.id = 'book-results-title';
        sec.appendChild(h2);
        var ul = create('ul', 'book-hits');
        for (var bh = 0; bh < bookHits.length; bh++) {
          var hb = bookHits[bh];
          var li = create('li', 'book-hit');
          var a = create('a', 'book-hit-link');
          a.href = '/book/' + encodeURIComponent(hb[0]) + '/';
          a.appendChild(create('span', 'book-hit-name', hb[1]));
          a.appendChild(create('span', 'book-hit-meta', hb[2] + (hb[3] ? ' · ' + hb[3] : '')));
          li.appendChild(a);
          ul.appendChild(li);
        }
        sec.appendChild(ul);
        results.appendChild(sec);
      }
      if (total > 0) {
        var vsec = create('section', 'result-section');
        vsec.setAttribute('aria-labelledby', 'verse-results-title');
        var vh2 = create('h2', 'section-title', '相关经文');
        vh2.id = 'verse-results-title';
        vsec.appendChild(vh2);
        var vul = create('ul', 'verse-hits');
        var start = (current - 1) * PER_PAGE;
        var end = Math.min(total, start + PER_PAGE);
        for (var idx = start; idx < end; idx++) {
          var item = matched[idx];
          var ib = books[item[0]];
          var vli = create('li', 'search-hit');
          var va = create('a', 'hit-link');
          va.href = '/book/' + encodeURIComponent(ib[0]) + '/' + item[1] + '/#v-' + item[3];
          var cite = ' ' + item[1] + (item[2] ? ':' + item[2] : '');
          va.appendChild(create('span', 'hit-cite', ib[1] + cite));
          var hitText = create('span', 'hit-text');
          var snippet = snippetText(item[4], terms);
          appendHighlighted(hitText, snippet, terms);
          va.appendChild(hitText);
          vli.appendChild(va);
          vul.appendChild(vli);
        }
        vsec.appendChild(vul);
        results.appendChild(vsec);
        var pager = renderPagination(current, totalPages, total, q, testament, book);
        if (pager) results.appendChild(pager);
      }
    }
    function loadIndex() {
      if (indexLoaded || indexLoading) return;
      if (!indexURL) {
        showIndexError();
        return;
      }
      indexLoading = true;
      showLoading('正在加载离线搜索索引…', '正在读取全站思高经文与用语对照表。');
      fetch(indexURL, { credentials: 'same-origin' }).then(function (res) {
        if (!res || !res.ok) throw new Error('index');
        return res.json();
      }).then(function (data) {
        if (!data || !Array.isArray(data.books) || !Array.isArray(data.verses)) throw new Error('index shape');
        books = data.books;
        verses = data.verses;
        t2sChars = data.t2sC && typeof data.t2sC === 'object' ? data.t2sC : {};
        t2sPhrases = data.t2sP && typeof data.t2sP === 'object' ? data.t2sP : {};
        maxPhrase = 0;
        Object.keys(t2sPhrases).forEach(function (key) {
          var len = Array.from(key).length;
          if (len > maxPhrase) maxPhrase = len;
        });
        indexLoaded = true;
        indexLoading = false;
        populateBookOptions(testament, book);
        runSearch();
      }).catch(function () {
        indexLoading = false;
        showIndexError();
      });
    }
    testSel.addEventListener('change', function () {
      syncQuery();
      testament = normalizeTestament(testSel.value);
      book = '';
      if (indexLoaded) populateBookOptions(testament, book);
      saveFilters();
      updateURL();
      applyFilters();
    });
    bookSel.addEventListener('change', function () {
      syncQuery();
      book = trim(bookSel.value);
      saveFilters();
      updateURL();
      applyFilters();
    });
    testSel.value = testament;
    updateReset();
    if (!rawQ) {
      if (book) {
        var savedOpt = create('option', '', book);
        savedOpt.value = book;
        savedOpt.selected = true;
        bookSel.appendChild(savedOpt);
        bookSel.value = book;
      }
      updateReset();
      return;
    }
    loadIndex();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
