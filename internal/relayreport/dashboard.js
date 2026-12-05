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

  // The Trends section (S1210): five per-day charts from the dash_landed_day
  // and dash_day rows of the page-wide project filter, every day from the
  // first to the last day of those rows (a day with no row is zero), drawn
  // as SVG bars. Landings stack by project and steps by vendor, each name
  // keeping its fill (--p0 to --p7) by name order. Each day is a focusable
  // group titled with its values; pointing at or focusing one writes them to
  // the readout and marks the day on every chart. The brush, a strip of steps
  // per day over the whole history, and the two date inputs set the range,
  // kept as from and to in the view state; Whole history clears it.
  var trends = document.getElementById("trends");
  var readout = document.getElementById("trend-readout");
  var readoutIdle = readout ? readout.textContent : "";
  var brush = document.getElementById("trend-brush");
  var trendFrom = document.getElementById("trend-from");
  var trendTo = document.getElementById("trend-to");
  var trendAll = document.getElementById("trend-all");
  // The controls, brush, readout and charts are hidden until drawTrends
  // draws them, so a page without JavaScript shows only the day table.
  var trendBox = document.getElementById("trend-charts");
  var dayMS = 86400000;
  // plotLeft leaves room for a y-axis label of about 8 characters.
  var trendW = 720, trendH = 150, plotBottom = 120, plotTop = 8, plotLeft = 48, brushH = 40;
  var trendDays = [];
  var trendByDay = {};
  var trendProjects = [];
  var trendVendors = [];
  var hotDay = "";
  var brushDrag = null;

  function isDay(text) { return /^\d{4}-\d{2}-\d{2}$/.test(text || "") && !isNaN(Date.parse(text + "T00:00:00Z")); }
  function money(n) {
    var cents = Math.round(n * 100);
    return "$" + Math.floor(cents / 100) + "." + String(cents % 100).padStart(2, "0");
  }

  // axisShort is a y-axis count in at most about 6 characters: 9,999 in
  // full, then 45k, then 12.3M; the readout and titles keep the full number.
  function axisShort(n) {
    if (n >= 1e6) { return String(Math.round(n / 1e5) / 10) + "M"; }
    if (n >= 1e4) { return Math.round(n / 1e3) + "k"; }
    return thousands(Math.round(n));
  }

  // axisMoney is a y-axis cost: $0.60 under $100, then whole dollars, then
  // the short form of axisShort.
  function axisMoney(n) {
    if (n < 100) { return money(n); }
    return "$" + (n < 1e4 ? String(Math.round(n)) : axisShort(n));
  }

  // historyDays lists every day from the first to the last day of the rows,
  // and the project and vendor names in name order.
  function historyDays() {
    var first = "";
    var last = "";
    var projects = {};
    var vendors = {};
    rows.forEach(function (r) {
      if ((r.kind !== "dash_day" && r.kind !== "dash_landed_day") || !isDay(r.day)) { return; }
      if (!first || r.day < first) { first = r.day; }
      if (!last || r.day > last) { last = r.day; }
      if (r.kind === "dash_landed_day") { projects[r.project] = true; } else { vendors[r.vendor] = true; }
    });
    trendProjects = Object.keys(projects).sort(byText);
    trendVendors = Object.keys(vendors).sort(byText);
    trendDays = [];
    if (!first) { return; }
    for (var t = Date.parse(first + "T00:00:00Z"); t <= Date.parse(last + "T00:00:00Z"); t += dayMS) {
      trendDays.push(new Date(t).toISOString().slice(0, 10));
    }
  }

  // trendSums sums the rows of project ("" is every project) per day.
  function trendSums(project) {
    var by = {};
    trendDays.forEach(function (d) {
      by[d] = { landed: 0, byProject: {}, steps: 0, byVendor: {}, failed: 0, tokens: 0, cost: 0 };
    });
    rows.forEach(function (r) {
      var s = by[r.day];
      if (!s || (project && r.project !== project)) { return; }
      if (r.kind === "dash_landed_day") {
        s.landed += r.landed;
        s.byProject[r.project] = (s.byProject[r.project] || 0) + r.landed;
      } else if (r.kind === "dash_day") {
        s.steps += r.steps;
        s.byVendor[r.vendor] = (s.byVendor[r.vendor] || 0) + r.steps;
        s.failed += r.failed;
        s.tokens += r.tokens;
        s.cost += r.cost_usd;
      }
    });
    return by;
  }

  // parts is " (a 1, b 2)" for the names with a count, or "".
  function parts(counts, names) {
    var list = names.filter(function (n) { return counts[n]; }).map(function (n) { return (n || "none") + " " + counts[n]; });
    return list.length ? " (" + list.join(", ") + ")" : "";
  }

  // trendText is a day's values, as the readout and each day's title say them.
  function trendText(day) {
    var s = trendByDay[day];
    var landed = totals.live_error ? "landings not known" : s.landed + " landed" + parts(s.byProject, trendProjects);
    return day + ": " + landed + "; " + s.steps + " steps" + parts(s.byVendor, trendVendors) + "; " + s.failed + " failed; " +
      thousands(s.tokens) + " tokens; " + (s.cost > 0 ? money(s.cost) : "cost not reported");
  }

  function svgAdd(parent, name, attrs) {
    var el = document.createElementNS(parent.namespaceURI, name);
    Object.keys(attrs || {}).forEach(function (key) { el.setAttribute(key, attrs[key]); });
    parent.appendChild(el);
    return el;
  }

  function svgText(parent, x, y, anchor, text) {
    svgAdd(parent, "text", { x: x, y: y, "text-anchor": anchor }).textContent = text;
  }

  // dayLabels marks the first day, the last day and the first day (Monday) of
  // each week, leaving out a week label too close to another label to read.
  function dayLabels(svg, days, step, y) {
    var last = days.length - 1;
    var lastX = -Infinity;
    var endX = plotLeft + last * step;
    days.forEach(function (d, i) {
      var x = plotLeft + i * step;
      var monday = new Date(Date.parse(d + "T00:00:00Z")).getUTCDay() === 1;
      if (i === 0 || i === last) {
        svgText(svg, i === 0 ? x : x + step, y, i === 0 ? "start" : "end", d.slice(5));
        lastX = x;
      } else if (monday && x - lastX >= 48 && endX - x >= 48) {
        svgText(svg, x + step / 2, y, "middle", d.slice(5));
        lastX = x;
      }
    });
  }

  // drawTrend draws one chart of days: an axis with 0 and the peak, and per
  // day a focusable group titled with the day's values that holds one bar,
  // or one part per series name.
  function drawTrend(svg, days, chart) {
    svg.textContent = "";
    var step = (trendW - plotLeft) / Math.max(days.length, 1);
    var barW = Math.max(1, step * 0.8);
    var peak = 0;
    days.forEach(function (d) { peak = Math.max(peak, chart.total(trendByDay[d])); });
    svgAdd(svg, "line", { class: "axis", x1: plotLeft, y1: plotBottom, x2: trendW, y2: plotBottom });
    svgAdd(svg, "line", { class: "axis", x1: plotLeft, y1: plotTop, x2: plotLeft, y2: plotBottom });
    svgText(svg, plotLeft - 4, plotBottom, "end", chart.format(0));
    if (peak > 0) { svgText(svg, plotLeft - 4, plotTop + 8, "end", chart.format(peak)); }
    days.forEach(function (d, i) {
      var s = trendByDay[d];
      var x = plotLeft + i * step;
      var g = svgAdd(svg, "g", { class: "tday", "data-day": d });
      g.setAttribute("tabindex", "0");
      var title = svgAdd(g, "title");
      title.textContent = trendText(d);
      svgAdd(g, "rect", { class: "thit", x: x, y: plotTop, width: step, height: plotBottom - plotTop });
      var y = plotBottom;
      chart.series(s).forEach(function (part) {
        if (!(part.n > 0)) { return; }
        var h = Math.max(1, part.n * (plotBottom - plotTop) / peak);
        y -= h;
        svgAdd(g, "rect", { class: part.fill, x: x + (step - barW) / 2, y: y, width: barW, height: h });
      });
    });
    dayLabels(svg, days, step, trendH - 4);
  }

  // stacked is the parts of a stacked bar, one per name with its fill.
  function stacked(counts, names) {
    return names.map(function (n, i) { return { n: counts[n] || 0, fill: "p" + (i % 8) }; });
  }

  var trendCharts = [
    { id: "trend-landed", total: function (s) { return s.landed; }, format: String,
      series: function (s) { return stacked(s.byProject, trendProjects); }, names: function () { return trendProjects; }, key: "byProject" },
    { id: "trend-steps", total: function (s) { return s.steps; }, format: String,
      series: function (s) { return stacked(s.byVendor, trendVendors); }, names: function () { return trendVendors; }, key: "byVendor" },
    { id: "trend-failed", total: function (s) { return s.failed; }, format: String,
      series: function (s) { return [{ n: s.failed, fill: "p1" }]; } },
    { id: "trend-tokens", total: function (s) { return s.tokens; }, format: axisShort,
      series: function (s) { return [{ n: s.tokens, fill: "p0" }]; } },
    { id: "trend-cost", total: function (s) { return s.cost; }, format: axisMoney,
      series: function (s) { return [{ n: s.cost, fill: "p1" }]; } }
  ];

  // legend lists the names a stacked chart draws for the filter, each with
  // its fill.
  function legend(chart) {
    var box = document.getElementById(chart.id + "-legend");
    if (!box) { return; }
    box.textContent = "";
    chart.names().forEach(function (name, i) {
      var drawn = trendDays.some(function (d) { return trendByDay[d][chart.key][name]; });
      if (!drawn) { return; }
      var entry = document.createElement("span");
      var swatch = document.createElement("span");
      swatch.className = "swatch p" + (i % 8);
      entry.appendChild(swatch);
      entry.appendChild(document.createTextNode((name || "none") + " "));
      box.appendChild(entry);
    });
  }

  // trendRange is the from and to days of the view state, kept inside the
  // history; a range that misses the history is the whole history.
  function trendRange() {
    var first = trendDays[0];
    var last = trendDays[trendDays.length - 1];
    var from = isDay(state.from) ? state.from : first;
    var to = isDay(state.to) ? state.to : last;
    if (from > to) { var swap = from; from = to; to = swap; }
    if (from > last || to < first) { return { from: first, to: last }; }
    return { from: from < first ? first : from, to: to > last ? last : to };
  }

  function brushSelect(a, b) {
    var sel = brush.querySelector(".tsel");
    if (!sel) { return; }
    var step = (trendW - plotLeft) / trendDays.length;
    sel.setAttribute("x", plotLeft + Math.min(a, b) * step);
    sel.setAttribute("width", (Math.abs(a - b) + 1) * step);
  }

  function drawBrush(range) {
    brush.textContent = "";
    var step = (trendW - plotLeft) / trendDays.length;
    var peak = 0;
    trendDays.forEach(function (d) { peak = Math.max(peak, trendByDay[d].steps); });
    svgAdd(brush, "line", { class: "axis", x1: plotLeft, y1: brushH - 1, x2: trendW, y2: brushH - 1 });
    trendDays.forEach(function (d, i) {
      var n = trendByDay[d].steps;
      if (!n) { return; }
      var h = Math.max(1, n * (brushH - 4) / peak);
      svgAdd(brush, "rect", { class: "p0", x: plotLeft + i * step, y: brushH - 1 - h, width: Math.max(1, step * 0.8), height: h });
    });
    svgAdd(brush, "rect", { class: "tsel", x: 0, y: 0, width: 0, height: brushH });
    brushSelect(trendDays.indexOf(range.from), trendDays.indexOf(range.to));
  }

  // brushIndex is the history day under the pointer.
  function brushIndex(event) {
    var box = brush.getBoundingClientRect();
    var x = (event.clientX - box.left) * trendW / Math.max(box.width, 1);
    var i = Math.floor((x - plotLeft) / ((trendW - plotLeft) / trendDays.length));
    return Math.min(trendDays.length - 1, Math.max(0, i));
  }

  // markDay marks day on every chart and writes its values to the readout.
  function markDay(day) {
    hotDay = trendByDay[day] ? day : "";
    trends.querySelectorAll("g.tday").forEach(function (g) {
      g.classList.toggle("hot", g.getAttribute("data-day") === hotDay);
    });
    if (readout) { readout.textContent = hotDay ? trendText(hotDay) : readoutIdle; }
  }

  function drawTrends() {
    if (!trends || !brush) { return; }
    historyDays();
    if (!trendDays.length) { return; }
    if (trendBox) { trendBox.hidden = false; }
    trendByDay = trendSums(state.project || "");
    var range = trendRange();
    var days = trendDays.filter(function (d) { return d >= range.from && d <= range.to; });
    trendCharts.forEach(function (chart) {
      var svg = document.getElementById(chart.id);
      if (!svg || svg.tagName.toLowerCase() !== "svg") { return; }
      drawTrend(svg, days, chart);
      if (chart.names) { legend(chart); }
    });
    drawBrush(range);
    if (trendFrom) { trendFrom.value = range.from; }
    if (trendTo) { trendTo.value = range.to; }
    markDay(days.indexOf(hotDay) >= 0 ? hotDay : "");
  }

  if (trends && brush) {
    var pointAt = function (event) {
      var g = event.target.closest ? event.target.closest("g.tday") : null;
      if (g) { markDay(g.getAttribute("data-day")); }
    };
    trends.addEventListener("pointerover", pointAt);
    trends.addEventListener("focusin", pointAt);
    brush.addEventListener("pointerdown", function (event) {
      if (!trendDays.length) { return; }
      brushDrag = { start: brushIndex(event) };
      if (brush.setPointerCapture) { brush.setPointerCapture(event.pointerId); }
      brushSelect(brushDrag.start, brushDrag.start);
      event.preventDefault();
    });
    brush.addEventListener("pointermove", function (event) {
      if (brushDrag) { brushSelect(brushDrag.start, brushIndex(event)); }
    });
    brush.addEventListener("pointerup", function (event) {
      if (!brushDrag) { return; }
      var a = brushDrag.start;
      var b = brushIndex(event);
      brushDrag = null;
      state.from = trendDays[Math.min(a, b)];
      state.to = trendDays[Math.max(a, b)];
      writeHash();
    });
    brush.addEventListener("pointercancel", function () {
      brushDrag = null;
      render();
    });
  }
  [trendFrom, trendTo].forEach(function (input, i) {
    if (!input) { return; }
    input.addEventListener("change", function () {
      var key = i === 0 ? "from" : "to";
      if (isDay(input.value)) { state[key] = input.value; } else { delete state[key]; }
      writeHash();
    });
  });
  if (trendAll) {
    trendAll.addEventListener("click", function () {
      delete state.from;
      delete state.to;
      writeHash();
    });
  }

  function render() {
    renderFilter();
    drawChart();
    renderEmpty();
    drawModels();
    drawTrends();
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
