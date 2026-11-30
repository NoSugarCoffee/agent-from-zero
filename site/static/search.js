// Search box: fetches search.json on first focus and matches the typed text as a plain substring.
// Substring matching needs no word segmentation, so Chinese works as typed.
(function () {
  var MAX_RESULTS = 20;
  var CONTEXT = 30;
  var form = document.querySelector("form.search");
  if (!form) return;
  var input = form.querySelector("input");
  var panel = form.querySelector(".results");
  var list = panel.querySelector(".hits");
  var status = panel.querySelector(".status");
  var root = form.dataset.root;
  var index = null; // null until fetched; an Error if the fetch failed
  var loading = null;
  form.hidden = false;

  function load() {
    if (!loading) {
      loading = fetch(root + "search.json")
        .then(function (response) {
          if (!response.ok) throw new Error("search.json: HTTP " + response.status);
          return response.json();
        })
        .then(function (entries) {
          // Lowercase once here instead of on every keystroke.
          index = entries.map(function (entry) {
            return { entry: entry, text: entry.text.toLowerCase(), title: entry.title.toLowerCase() };
          });
        })
        .catch(function (error) {
          index = error;
        });
    }
    return loading;
  }

  function find(query) {
    var needle = query.toLowerCase();
    var hits = [];
    for (var i = 0; i < index.length && hits.length <= MAX_RESULTS; i++) {
      var item = index[i];
      var at = item.text.indexOf(needle);
      if (at >= 0) hits.push({ entry: item.entry, at: at, length: needle.length });
      else if (item.title.indexOf(needle) >= 0) hits.push({ entry: item.entry, at: -1, length: 0 });
    }
    return hits;
  }

  // The text is cut and marked with DOM nodes: indexed text is never parsed as HTML.
  function snippet(hit) {
    var span = document.createElement("span");
    span.className = "snippet";
    var text = hit.entry.text;
    if (hit.at < 0) {
      span.textContent = text.slice(0, CONTEXT * 2);
      return span;
    }
    var from = Math.max(0, hit.at - CONTEXT);
    var to = Math.min(text.length, hit.at + hit.length + CONTEXT);
    if (from > 0) span.append("…");
    span.append(text.slice(from, hit.at));
    var mark = document.createElement("mark");
    mark.textContent = text.slice(hit.at, hit.at + hit.length);
    span.append(mark, text.slice(hit.at + hit.length, to));
    if (to < text.length) span.append("…");
    return span;
  }

  function result(hit) {
    var item = document.createElement("li");
    var link = document.createElement("a");
    link.href = root + hit.entry.chapter + "/#" + hit.entry.id;
    var where = document.createElement("span");
    where.className = "where";
    where.textContent = hit.entry.label + " · " + hit.entry.title;
    link.append(where, snippet(hit));
    item.append(link);
    return item;
  }

  // Shows the hit links and, below them, one status line (empty when there is nothing to say).
  function open(items, note) {
    list.replaceChildren.apply(list, items);
    status.textContent = note;
    panel.hidden = false;
  }

  function close() {
    panel.hidden = true;
  }

  function links() {
    return list.querySelectorAll("a");
  }

  function render() {
    if (index instanceof Error) return open([], "搜索现在用不了：索引没有加载成功。");
    var query = input.value.trim();
    if (!query) return close();
    if (index === null) return open([], "正在加载索引…");
    var hits = find(query);
    if (!hits.length) return open([], "没有找到");
    open(hits.slice(0, MAX_RESULTS).map(result), hits.length > MAX_RESULTS ? "还有更多，只列了前 " + MAX_RESULTS + " 条。" : "");
  }

  // Arrow keys walk input -> result 1 -> ... -> last result; ArrowUp from the first result returns to the input.
  function move(step) {
    var all = Array.from(links());
    var next = all.indexOf(document.activeElement) + step;
    if (next < 0) input.focus();
    else if (all.length) all[Math.min(next, all.length - 1)].focus();
  }

  // Fetch on first focus only. Re-rendering on every focus would reopen the list right after Escape returns focus here.
  input.addEventListener("focus", function () {
    if (index === null) load().then(render);
  });
  input.addEventListener("input", render);
  form.addEventListener("keydown", function (event) {
    // While an input method composes (pinyin), Enter commits the letters and the arrows pick a candidate;
    // the list follows on the input event that the commit fires.
    if (event.isComposing || event.keyCode === 229) return;
    if (event.key === "Escape") {
      if (panel.hidden) return;
      // type=search would otherwise clear the field on Escape; the query stays.
      event.preventDefault();
      close();
      input.focus();
    } else if (event.key === "ArrowDown") {
      event.preventDefault();
      if (panel.hidden) render();
      else move(1);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      move(-1);
    } else if (event.key === "Enter" && document.activeElement === input) {
      var first = links()[0];
      if (first) first.click();
    }
  });
  // A result inside the current page is a same-document jump, which would leave the list open over the target.
  list.addEventListener("click", close);
  // Clicking elsewhere closes the list; a click inside the form (a result) keeps it.
  document.addEventListener("click", function (event) {
    if (!form.contains(event.target)) close();
  });
  form.addEventListener("focusout", function (event) {
    if (event.relatedTarget && !form.contains(event.relatedTarget)) close();
  });
})();
