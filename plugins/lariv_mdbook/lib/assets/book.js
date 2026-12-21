(function () {
  var themeKey = "lariv-mdbook-theme";
  var sidebarKey = "lariv-mdbook-sidebar";

  function applyTheme(theme) {
    if (theme === "dark" || theme === "light") {
      document.documentElement.setAttribute("data-theme", theme);
    } else {
      document.documentElement.removeAttribute("data-theme");
    }
  }

  try {
    var savedTheme = localStorage.getItem(themeKey);
    if (savedTheme) applyTheme(savedTheme);
    if (window.innerWidth > 900 && localStorage.getItem(sidebarKey) === "hidden") {
      document.body.classList.add("sidebar-hidden");
    }
  } catch (_) {}

  var toggleSidebar = document.getElementById("book-sidebar-toggle");
  if (toggleSidebar) {
    toggleSidebar.addEventListener("click", function () {
      if (window.innerWidth <= 900) {
        document.body.classList.toggle("sidebar-open");
        return;
      }
      var hidden = document.body.classList.toggle("sidebar-hidden");
      try {
        localStorage.setItem(sidebarKey, hidden ? "hidden" : "open");
      } catch (_) {}
    });
  }

  var toggleTheme = document.getElementById("book-theme-toggle");
  if (toggleTheme) {
    toggleTheme.addEventListener("click", function () {
      var cur = document.documentElement.getAttribute("data-theme");
      var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
      var next = cur === "dark" ? "light" : cur === "light" ? "dark" : prefersDark ? "light" : "dark";
      applyTheme(next);
      try {
        localStorage.setItem(themeKey, next);
      } catch (_) {}
    });
  }

  var input = document.getElementById("book-search-input");
  var results = document.getElementById("book-search-results");
  var indexData = null;
  var loading = false;

  function siteRoot() {
    var raw = (document.body.getAttribute("data-site-url") || "/").trim();
    if (!raw.endsWith("/")) raw += "/";
    return raw;
  }

  function loadIndex(cb) {
    if (indexData) { cb(indexData); return; }
    if (loading) return;
    loading = true;
    fetch(siteRoot() + "searchindex.json")
      .then(function (r) { return r.ok ? r.json() : []; })
      .then(function (data) { indexData = Array.isArray(data) ? data : []; loading = false; cb(indexData); })
      .catch(function () { loading = false; });
  }

  function renderHits(query) {
    if (!results) return;
    var q = query.trim().toLowerCase();
    if (!q) { results.innerHTML = ""; results.hidden = true; return; }
    loadIndex(function (docs) {
      var matches = [];
      for (var i = 0; i < docs.length; i++) {
        var doc = docs[i];
        var hayTitle = (doc.title || "").toLowerCase();
        var hayBody = (doc.body || "").toLowerCase();
        var pos = hayBody.indexOf(q);
        if (hayTitle.indexOf(q) >= 0 || pos >= 0) {
          var start = Math.max(0, pos - 40);
          var snippet = (doc.body || "").slice(start, start + 120);
          matches.push({ title: doc.title, path: doc.path, snippet: snippet });
          if (matches.length >= 12) break;
        }
      }
      results.innerHTML = "";
      if (matches.length === 0) {
        var empty = document.createElement("div");
        empty.className = "book-search-hit";
        empty.textContent = "No results found.";
        results.appendChild(empty);
      } else {
        for (var j = 0; j < matches.length; j++) {
          var m = matches[j];
          var a = document.createElement("a");
          a.className = "book-search-hit";
          a.href = siteRoot() + m.path;
          var t = document.createElement("div");
          t.className = "book-search-hit-title";
          t.textContent = m.title;
          var s = document.createElement("div");
          s.className = "book-search-hit-snippet";
          s.textContent = m.snippet;
          a.appendChild(t);
          a.appendChild(s);
          results.appendChild(a);
        }
      }
      results.hidden = false;
    });
  }

  if (input && results) {
    input.addEventListener("input", function () { renderHits(input.value); });
    document.addEventListener("click", function (ev) {
      if (!results.contains(ev.target) && ev.target !== input) {
        results.hidden = true;
      }
    });
  }
})();
