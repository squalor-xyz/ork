// SPDX-License-Identifier: GPL-3.0-or-later
// The all-projects dashboard script (S1208, proposed; adj 946 and 947 decided
// the drill-down and plain JavaScript): no library and no network. It reads the rows the page
// embeds, keeps the view state in the URL hash as key=value pairs joined by &,
// filters every per-project row, bar part and legend entry to one project and
// sorts the tables. Later slices add their panels to the same render pass
// through window.orkDashboard.
(function () {
  "use strict";
  var source = document.getElementById("dashboard-data");
  var data = source ? JSON.parse(source.textContent) : {};
  var rows = data.rows || [];
  // The view state: project, run, range, from, to and sort; later slices add
  // keys (S1209: mproject and mrole, the Roles and models selects).
  var state = {};
  var panels = [];

  // fmtTime is the wall clock of an RFC3339 time, HH:MM, in the zone the
  // builder wrote it in; fmtDay is its day. S1203 changes the zone here.
  function fmtTime(iso) { return iso ? String(iso).slice(11, 16) : ""; }
  function fmtDay(iso) { return iso ? String(iso).slice(0, 10) : ""; }

  function count(n, one, many) { return n === 1 ? "1 " + one : n + " " + many; }

  function decode(text) {
    try { return decodeURIComponent(text); } catch (e) { return text; }
  }

  function readHash() {
    var next = {};
    location.hash.replace(/^#/, "").split("&").forEach(function (pair) {
      if (!pair) { return; }
      var i = pair.indexOf("=");
      next[decode(i < 0 ? pair : pair.slice(0, i))] = i < 0 ? "" : decode(pair.slice(i + 1));
    });
    Object.keys(state).forEach(function (key) { delete state[key]; });
    Object.assign(state, next);
  }

  // writeHash puts the state in the hash; the hashchange event renders it.
  function writeHash() {
    var hash = Object.keys(state).filter(function (key) { return state[key]; }).map(function (key) {
      return encodeURIComponent(key) + "=" + encodeURIComponent(state[key]);
    }).join("&");
    if (hash === location.hash.replace(/^#/, "")) {
      render();
      return;
    }
    location.hash = hash;
  }

  var totals = rows.find(function (r) { return r.kind === "dash_totals"; }) || {};
  var lede = document.getElementById("lede");
  var ledeAll = lede ? lede.textContent : "";
  var cards = Array.from(document.querySelectorAll("[data-total]"));
  var cardsAll = cards.map(function (card) { return card.textContent; });

  function renderFilter() {
    var project = state.project || "";
    var row = rows.find(function (r) { return r.kind === "dash_project" && r.project === project; });
    document.querySelectorAll("[data-project]").forEach(function (el) {
      el.style.display = project && el.getAttribute("data-project") !== project ? "none" : "";
    });
    document.querySelectorAll("[data-filter-project]").forEach(function (button) {
      var on = button.getAttribute("data-filter-project") === project;
      button.classList.toggle("on", on);
      button.setAttribute("aria-pressed", on ? "true" : "false");
    });
    var bar = document.getElementById("filter");
    if (bar) {
      bar.classList.toggle("on", Boolean(project));
      document.getElementById("filter-text").textContent = project ? "Showing " + project : "All projects";
      document.getElementById("filter-clear").hidden = !project;
    }
    document.querySelectorAll(".nofilter").forEach(function (el) { el.hidden = !project; });
    // Under a live error the lede and the cards keep the text the page has.
    if (lede && !totals.live_error) {
      if (!project) {
        lede.textContent = ledeAll;
      } else if (row) {
        lede.textContent = project + ": " + count(row.running, "run", "runs") + " in progress; " +
          count(row.needs_you, "item needs", "items need") + " you; " +
          count(row.landed_24h, "run", "runs") + " landed in the last 24 hours.";
      } else {
        lede.textContent = "No project named " + project + " on this page.";
      }
    }
    cards.forEach(function (card, i) {
      card.textContent = project ? String(row ? row[card.getAttribute("data-total")] : 0) : cardsAll[i];
    });
  }

  // drawChart redraws the landings by hour from the dash_hour rows of the
  // filtered project, with the layout of the builder's chart: the tallest bar
  // sets the scale, and each project keeps its fill from the legend. It also
  // rewrites the line of landings before the first bar for that project, and
  // sets chartEmpty when the project has no landing in the 24 hours.
  var chartDrawn = false;
  var chartEmpty = false;
  var undrawnLine = document.getElementById("undrawn");
  var undrawnAll = undrawnLine ? undrawnLine.textContent : "";
  function drawChart() {
    var svg = document.getElementById("landings");
    var project = state.project || "";
    chartEmpty = false;
    if (!svg || (!project && !chartDrawn)) { return; }
    chartDrawn = Boolean(project);
    var ns = svg.namespaceURI;
    var top = Number(svg.getAttribute("data-top"));
    var room = Number(svg.getAttribute("data-label-h"));
    var width = svg.getAttribute("data-bar-w");
    var fills = {};
    svg.closest("section").querySelectorAll("[data-fill]").forEach(function (el) {
      fills[el.getAttribute("data-project")] = el.getAttribute("data-fill");
    });
    var order = Object.keys(fills).sort();
    var bars = Array.from(svg.querySelectorAll("g.bar"));
    var counts = bars.map(function (g) {
      var at = Date.parse(g.getAttribute("data-hour"));
      var c = {};
      rows.forEach(function (r) {
        if (r.kind === "dash_hour" && Date.parse(r.hour) === at && (!project || r.project === project)) {
          c[r.project] = (c[r.project] || 0) + r.count;
        }
      });
      return c;
    });
    var peak = 1;
    var drawn = 0;
    counts.forEach(function (c) {
      var total = Object.keys(c).reduce(function (sum, name) { return sum + c[name]; }, 0);
      peak = Math.max(peak, total);
      drawn += total;
    });
    // A landing in an hour that has no bar is one before the first bar.
    var hours = bars.map(function (g) { return Date.parse(g.getAttribute("data-hour")); });
    var undrawn = rows.reduce(function (sum, r) {
      var hit = r.kind === "dash_hour" && (!project || r.project === project) && hours.indexOf(Date.parse(r.hour)) < 0;
      return hit ? sum + r.count : sum;
    }, 0);
    if (undrawnLine) {
      undrawnLine.textContent = !project ? undrawnAll : count(undrawn, "earlier landing", "earlier landings") +
        " (before " + fmtTime(bars.length ? bars[0].getAttribute("data-hour") : "") +
        ") not drawn; the Landed 24 h count includes them.";
      undrawnLine.hidden = Boolean(project) && undrawn === 0;
    }
    chartEmpty = Boolean(project) && drawn === 0 && undrawn === 0;
    bars.forEach(function (g, i) {
      g.querySelectorAll("rect, text.total").forEach(function (el) { el.remove(); });
      var x = g.getAttribute("data-x");
      var label = g.querySelector("text");
      var y = top;
      var total = 0;
      order.forEach(function (name) {
        var n = counts[i][name] || 0;
        if (!n || fills[name] === undefined) { return; }
        var h = Math.max(1, Math.floor(n * (top - room) / peak));
        y -= h;
        total += n;
        var rect = document.createElementNS(ns, "rect");
        rect.setAttribute("class", "p" + fills[name]);
        rect.setAttribute("data-project", name);
        rect.setAttribute("x", x);
        rect.setAttribute("y", y);
        rect.setAttribute("width", width);
        rect.setAttribute("height", h);
        var title = document.createElementNS(ns, "title");
        title.textContent = name + ": " + n + " landed, " + fmtTime(g.getAttribute("data-hour"));
        rect.appendChild(title);
        g.insertBefore(rect, label);
      });
      if (total) {
        var text = document.createElementNS(ns, "text");
        text.setAttribute("class", "total");
        text.setAttribute("x", x);
        text.setAttribute("y", y);
        text.setAttribute("dy", "-3");
        text.textContent = total;
        g.insertBefore(text, label);
      }
    });
  }

  // The sort of each table is kept as sort=TABLEID:COL:asc|desc, one entry
  // per sorted table, joined by commas.
  function readSorts() {
    var sorts = {};
    String(state.sort || "").split(",").forEach(function (part) {
      var f = part.split(":");
      if (f.length === 3 && /^\d+$/.test(f[1]) && (f[2] === "asc" || f[2] === "desc")) {
        sorts[f[0]] = { col: Number(f[1]), dir: f[2] };
      }
    });
    return sorts;
  }

  function writeSorts(sorts) {
    state.sort = Object.keys(sorts).map(function (id) {
      return id + ":" + sorts[id].col + ":" + sorts[id].dir;
    }).join(",");
  }

  // A cell's sort value is its data-sort attribute when set, else its text.
  function sortValue(row, col) {
    var cell = row.cells[col];
    if (!cell) { return ""; }
    return cell.hasAttribute("data-sort") ? cell.getAttribute("data-sort") : cell.textContent.trim();
  }

  // A value that starts with a number ("3", "3 over cap", "$0.50", "40 min")
  // sorts as that number, before text; text sorts with its digits as numbers.
  function sortNumber(text) {
    var m = /^\$?(-?\d+(?:\.\d+)?)(?:\s|$)/.exec(text);
    return m ? Number(m[1]) : null;
  }

  function compare(a, b) {
    var na = sortNumber(a);
    var nb = sortNumber(b);
    if (na !== null && nb !== null) { return na - nb; }
    if (na !== null) { return -1; }
    if (nb !== null) { return 1; }
    return a.localeCompare(b, undefined, { numeric: true });
  }

  var tables = Array.from(document.querySelectorAll("table.sortable"));
  var original = new Map();
  tables.forEach(function (table) {
    if (!table.tBodies[0] || !table.tHead) { return; }
    original.set(table, Array.from(table.tBodies[0].rows));
    Array.from(table.tHead.rows[0].cells).forEach(function (th, col) {
      var button = th.querySelector("button");
      if (!button) { return; }
      button.addEventListener("click", function () {
        var sorts = readSorts();
        var now = sorts[table.id];
        sorts[table.id] = { col: col, dir: now && now.col === col && now.dir === "asc" ? "desc" : "asc" };
        writeSorts(sorts);
        writeHash();
      });
    });
  });

  function renderSort() {
    var sorts = readSorts();
    tables.forEach(function (table) {
      var body = table.tBodies[0];
      if (!original.has(table)) { return; }
      var s = sorts[table.id];
      var list = original.get(table).slice();
      if (s) {
        list = list.map(function (row, i) { return { row: row, i: i }; }).sort(function (x, y) {
          var c = compare(sortValue(x.row, s.col), sortValue(y.row, s.col));
          return (s.dir === "desc" ? -c : c) || x.i - y.i;
        }).map(function (x) { return x.row; });
      }
      list.forEach(function (row) { body.appendChild(row); });
      Array.from(table.tHead.rows[0].cells).forEach(function (th, col) {
        if (s && s.col === col) {
          th.setAttribute("aria-sort", s.dir === "asc" ? "ascending" : "descending");
        } else {
          th.removeAttribute("aria-sort");
        }
      });
    });
  }

  // renderEmpty fills each section's hidden filter-empty line when the filter
  // leaves its table with no row, or its chart with no landing, and hides the
  // empty table or chart; with no filter the lines are hidden again.
  function renderEmpty() {
    var project = state.project || "";
    document.querySelectorAll(".filter-empty").forEach(function (note) {
      var target = note.closest("section").querySelector("table, svg");
      var empty = false;
      if (project && target) {
        if (target.tagName.toLowerCase() === "svg") {
          empty = chartEmpty;
        } else {
          empty = !Array.from(target.tBodies[0].rows).some(function (row) { return row.style.display !== "none"; });
        }
      }
      note.textContent = empty ? note.getAttribute("data-empty").replace("{project}", project) : "";
      note.hidden = !empty;
      if (target) { target.style.display = empty ? "none" : ""; }
    });
  }

  // The Roles and models panel (S1209): the dash_model rows of the range
  // (default 24h), project and role in the view state, summed per role, vendor
  // and model and written in the formats of the builder's no-script view. The
  // panel's project is mproject when the select set it ("*" is all projects),
  // else the page-wide project filter; a page-wide filter click clears
  // mproject, so the select follows it.
  var modelTable = document.getElementById("model-rows");
  var modelEmpty = document.getElementById("models-empty");
  var modelProject = document.getElementById("models-project");
  var modelRole = document.getElementById("models-role");
  var rangeButtons = Array.from(document.querySelectorAll("[data-range]"));

  function thousands(n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ","); }

  function modelProjectOf() {
    if (state.mproject === undefined) { return state.project || ""; }
    return state.mproject === "*" ? "" : state.mproject;
  }

  // pick sets a select to value, adding an option when it has none for it.
  function pick(select, value) {
    if (!Array.from(select.options).some(function (o) { return o.value === value; })) {
      var option = document.createElement("option");
      option.value = value;
      option.textContent = value;
      select.appendChild(option);
    }
    select.value = value;
  }

  // modelCell is a cell with text; a number cell is right-aligned and sorts
  // by sort when it is not null.
  function modelCell(text, num, sort) {
    var td = document.createElement("td");
    if (num) { td.className = "num"; }
    if (num && sort !== null) { td.setAttribute("data-sort", String(sort)); }
    td.textContent = text;
    return td;
  }

  function byText(a, b) { return a < b ? -1 : a > b ? 1 : 0; }

  function drawModels() {
    if (!modelTable) { return; }
    var range = state.range || "24h";
    var project = modelProjectOf();
    var role = state.mrole || "";
    rangeButtons.forEach(function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-range") === range ? "true" : "false");
    });
    pick(modelProject, project);
    pick(modelRole, role);
    var sums = {};
    var list = [];
    rows.forEach(function (r) {
      if (r.kind !== "dash_model" || r.window !== range || (project && r.project !== project) || (role && r.role !== role)) { return; }
      var key = JSON.stringify([r.role, r.vendor, r.model]);
      var s = sums[key];
      if (!s) {
        s = sums[key] = { role: r.role, vendor: r.vendor, model: r.model, steps: 0, ok: 0, tokens: 0, seconds: 0, landed: 0, cost: 0, known: false };
        list.push(s);
      }
      s.steps += r.steps;
      s.ok += r.ok;
      s.tokens += r.tokens;
      s.seconds += r.seconds;
      s.landed += r.landed;
      s.cost += r.cost_usd;
      s.known = s.known || r.cost_known;
    });
    list.sort(function (a, b) { return byText(a.role, b.role) || byText(a.vendor, b.vendor) || byText(a.model, b.model); });
    var fresh = list.map(function (s) {
      var share = s.steps ? Math.round(s.ok * 100 / s.steps) : 0;
      var tenths = Math.round(s.seconds / 360);
      var cents = Math.round(s.cost * 100);
      var spent = Math.floor(cents / 100) + "." + String(cents % 100).padStart(2, "0");
      var tr = document.createElement("tr");
      [
        modelCell(s.role, false), modelCell(s.vendor, false), modelCell(s.model, false),
        modelCell(String(s.steps), true, s.steps), modelCell(share + "%", true, share),
        totals.live_error ? modelCell("Not known", true, null) : s.role === "implementer" ? modelCell(String(s.landed), true, s.landed) : modelCell("-", true, -1),
        modelCell(thousands(s.tokens), true, s.tokens),
        s.known ? modelCell("$" + spent, true, spent) : modelCell("not reported", true, -1),
        modelCell(Math.floor(tenths / 10) + "." + (tenths % 10), true, s.seconds)
      ].forEach(function (td) { tr.appendChild(td); });
      return tr;
    });
    var body = modelTable.tBodies[0];
    body.textContent = "";
    fresh.forEach(function (tr) { body.appendChild(tr); });
    // The sort pass that follows orders the new rows by the kept sort.
    original.set(modelTable, fresh);
    modelEmpty.hidden = fresh.length > 0;
  }

  rangeButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      state.range = button.getAttribute("data-range");
      writeHash();
    });
  });
  if (modelProject) {
    modelProject.addEventListener("change", function () {
      state.mproject = modelProject.value || "*";
      writeHash();
    });
  }
  if (modelRole) {
    modelRole.addEventListener("change", function () {
      state.mrole = modelRole.value;
      writeHash();
    });
  }

  function render() {
    renderFilter();
    drawChart();
    renderEmpty();
    drawModels();
    renderSort();
    panels.forEach(function (panel) { panel(state, rows); });
  }

  document.addEventListener("click", function (event) {
    var button = event.target.closest ? event.target.closest("[data-filter-project]") : null;
    if (button) {
      state.project = button.getAttribute("data-filter-project");
      delete state.mproject;
      writeHash();
    }
  });
  var clear = document.getElementById("filter-clear");
  if (clear) {
    clear.addEventListener("click", function () {
      delete state.project;
      delete state.mproject;
      writeHash();
    });
  }
  window.addEventListener("hashchange", function () {
    readHash();
    render();
  });

  window.orkDashboard = { rows: rows, state: state, render: render, panels: panels, fmtTime: fmtTime, fmtDay: fmtDay };
  readHash();
  render();
})();
