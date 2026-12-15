/* Bio-Medical Waste Manifest Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api: the four colour categories,
 * the append-only ledger, the handover grouping, the Form IV field list and the
 * derivation of the annual return. This file reads the answers and draws them.
 * It works nothing out for itself, so there is no second copy of a weight, a
 * total or a form layout to drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a facility name, an authorisation number or a note is whatever the clinic
 * typed, and it goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* The interface sends grams, because grams are what the register keeps. The
   * kilogram figure the clinic types is parsed here only to put an integer on
   * the wire; the Go side parses it again and is the one that decides. */
  function gramsFromKg(raw) {
    var text = String(raw === undefined || raw === null ? "" : raw).trim();
    if (!/^[+-]?(\d+(\.\d{0,3})?|\.\d{1,3})$/.test(text)) {
      throw new Error("“" + text + "” is not a weight in kilograms, to three decimal places at most");
    }
    var negative = text.charAt(0) === "-";
    if (negative || text.charAt(0) === "+") text = text.slice(1);
    var bits = text.split(".");
    var whole = bits[0] === "" ? "0" : bits[0];
    var frac = (bits.length > 1 ? bits[1] : "");
    while (frac.length < 3) frac += "0";
    var grams = parseInt(whole, 10) * 1000 + parseInt(frac, 10);
    return negative ? -grams : grams;
  }

  /* ---------- state the page keeps ---------- */

  var state = null;        // the last /api/state payload
  var correcting = null;   // the register row being corrected

  function categoryByCode(code) {
    if (!state) return null;
    for (var i = 0; i < state.categories.length; i++) {
      if (state.categories[i].code === code) return state.categories[i];
    }
    return null;
  }

  function labelFor(code) {
    var found = categoryByCode(code);
    return found ? found.label : code;
  }

  function catChip(code) {
    var span = el("span", "cat " + code, labelFor(code));
    return span;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "register") loadRegister();
    if (name === "manifests") loadManifests();
    if (name === "return") loadReturn();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- state ---------- */

  function loadState() {
    return api("GET", "api/state").then(function (payload) {
      state = payload;
      drawState();
      return payload;
    });
  }

  function drawState() {
    byId("data-file").textContent = state.dataFile.replace(/^.*\//, "");
    byId("data-file-full").textContent = state.dataFile;

    fillCategorySelect(byId("g-category"), true);
    fillCategorySelect(byId("h-category"), false);
    fillCategorySelect(byId("r-category"), false, "Every category");
    drawStock();
    drawFacilities();
    drawYears();
    drawRules();
    fillSettings();
    noteForCategory();

    if (!byId("g-date").value) byId("g-date").value = state.today;
    if (!byId("h-date").value) byId("h-date").value = state.today;
    if (!byId("day-pick").value) byId("day-pick").value = state.today;

    byId("manifest-notice").textContent = "";
  }

  function fillCategorySelect(select, keepChoice, blankLabel) {
    if (!select) return;
    var chosen = keepChoice ? select.value : "";
    clear(select);
    if (blankLabel) select.appendChild(new Option(blankLabel, ""));
    state.categories.forEach(function (c) {
      select.appendChild(new Option(c.label, c.code));
    });
    if (chosen) select.value = chosen;
  }

  function drawStock() {
    var box = byId("stock-counts");
    clear(box);
    state.stock.forEach(function (line) {
      var card = el("div", "c" + (line.grams < 0 ? " neg" : ""));
      var n = el("div", "n", line.kg);
      n.appendChild(el("span", "u", " kg"));
      card.appendChild(n);
      card.appendChild(el("div", "l", line.label));
      box.appendChild(card);
    });
    var total = el("div", "c");
    var tn = el("div", "n", state.stockTotal);
    tn.appendChild(el("span", "u", " kg"));
    total.appendChild(tn);
    total.appendChild(el("div", "l", "All categories"));
    box.appendChild(total);
  }

  function drawFacilities() {
    var select = byId("h-known");
    clear(select);
    select.appendChild(new Option("— type a new one below —", ""));
    state.facilities.forEach(function (rc, i) {
      select.appendChild(new Option(rc.facility, String(i)));
    });
  }

  function drawYears() {
    var select = byId("ret-year");
    var chosen = select.value;
    clear(select);
    state.years.forEach(function (year) {
      var label = state.params.returnPeriod === "financial"
        ? ("financial year " + year + "–" + String((year + 1) % 100).padStart(2, "0"))
        : ("calendar year " + year);
      select.appendChild(new Option(label, String(year)));
    });
    if (chosen && select.querySelector('option[value="' + chosen + '"]')) select.value = chosen;
  }

  function drawRules() {
    var box = byId("rules-body");
    clear(box);
    var grid = el("div", "catgrid");
    state.categories.forEach(function (c) {
      var card = el("div", "catcard");
      var h = el("h3");
      h.appendChild(catChip(c.code));
      card.appendChild(h);
      var dl = el("dl");
      [["What goes in it", c.contains], ["Container", c.container], ["Treatment and disposal", c.treatment]]
        .forEach(function (pair) {
          dl.appendChild(el("dt", null, pair[0]));
          dl.appendChild(el("dd", null, pair[1]));
        });
      card.appendChild(dl);
      grid.appendChild(card);
    });
    box.appendChild(grid);
  }

  function noteForCategory() {
    var chosen = categoryByCode(byId("g-category").value);
    byId("g-catnote").textContent = chosen ? chosen.contains : "";
  }
  byId("g-category").addEventListener("change", noteForCategory);

  /* ---------- appending entries ---------- */

  function appendEntry(entry) {
    return api("POST", "api/entry", entry).then(function (saved) {
      flash("Entry " + saved.id + " appended: " + labelFor(saved.category) + ", " +
        (saved.weightGrams / 1000).toFixed(3) + " kg on " + saved.on +
        (saved.supersedes ? " (supersedes entry " + saved.supersedes + ")" : ""), "ok");
      return loadState();
    });
  }

  byId("gen-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var grams;
    try { grams = gramsFromKg(byId("g-weight").value); } catch (err) { return fail(err); }
    appendEntry({
      kind: "generated",
      on: byId("g-date").value,
      category: byId("g-category").value,
      weightGrams: grams,
      note: byId("g-note").value,
      by: byId("g-by").value
    }).then(function () {
      byId("g-weight").value = "";
      byId("g-note").value = "";
      drawDay();
    }).catch(fail);
  });

  byId("h-known").addEventListener("change", function () {
    var index = byId("h-known").value;
    if (index === "") return;
    var rc = state.facilities[parseInt(index, 10)];
    if (!rc) return;
    byId("h-facility").value = rc.facility;
    byId("h-auth").value = rc.authorisation;
    byId("h-vehicle").value = rc.vehicle;
    byId("h-collector").value = rc.collector;
  });

  byId("hand-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var grams;
    try { grams = gramsFromKg(byId("h-weight").value); } catch (err) { return fail(err); }
    appendEntry({
      kind: "handover",
      on: byId("h-date").value,
      category: byId("h-category").value,
      weightGrams: grams,
      receiver: {
        facility: byId("h-facility").value,
        authorisation: byId("h-auth").value,
        vehicle: byId("h-vehicle").value,
        collector: byId("h-collector").value,
        manifestRef: byId("h-ref").value
      },
      note: byId("h-note").value
    }).then(function () {
      byId("h-weight").value = "";
      byId("h-note").value = "";
    }).catch(fail);
  });

  /* ---------- a day at a time ---------- */

  function drawDay() {
    var on = byId("day-pick").value;
    if (!on) return;
    api("GET", "api/day" + query({ on: on })).then(function (payload) {
      var body = byId("day-table").querySelector("tbody");
      clear(body);
      payload.generated.forEach(function (line, i) {
        var tr = el("tr");
        var td = el("td");
        td.appendChild(catChip(line.category));
        tr.appendChild(td);
        tr.appendChild(el("td", "num", line.kg + " kg"));
        tr.appendChild(el("td", "num", payload.handedOver[i].kg + " kg"));
        tr.appendChild(el("td", "num", payload.stock[i].kg + " kg"));
        body.appendChild(tr);
      });
    }).catch(fail);
  }
  byId("day-pick").addEventListener("change", drawDay);

  /* ---------- the register ---------- */

  function loadRegister() {
    var params = {
      from: byId("r-from").value,
      to: byId("r-to").value,
      category: byId("r-category").value
    };
    return api("GET", "api/register" + query(params)).then(function (payload) {
      var body = byId("register-table").querySelector("tbody");
      clear(body);
      byId("register-empty").hidden = payload.rows.length > 0;
      payload.rows.forEach(function (row) { body.appendChild(registerRow(row)); });
    }).catch(fail);
  }

  function registerRow(row) {
    var tr = el("tr", row.stands ? "" : "dead");
    tr.appendChild(el("td", "mono", "#" + row.id));

    var day = el("td", "mono", row.on);
    if (row.writtenUpLate) day.appendChild(el("span", "sub2", "written up " + row.recordedAt.slice(0, 10)));
    tr.appendChild(day);

    tr.appendChild(el("td", null, row.kind === "handover" ? "Handed over" : "Generated"));

    var cat = el("td");
    cat.appendChild(catChip(row.category));
    tr.appendChild(cat);

    var weight = el("td", "num weight", row.void ? "—" : row.weightKg + " kg");
    tr.appendChild(weight);

    var who = el("td", null, row.receiver && row.receiver.facility ? row.receiver.facility : "");
    if (row.receiver && row.receiver.vehicle) who.appendChild(el("span", "sub2", row.receiver.vehicle));
    tr.appendChild(who);

    var statusClass = row.stands ? (row.supersedes ? "fix" : "ok") : "gone";
    var status = el("td");
    status.appendChild(el("span", "st " + statusClass, row.status));
    if (row.reason) status.appendChild(el("span", "sub2", row.reason));
    tr.appendChild(status);

    var acts = el("td", "acts");
    if (row.stands && !row.void) {
      var button = el("button", null, "Correct");
      button.type = "button";
      button.addEventListener("click", function () { openCorrection(row); });
      acts.appendChild(button);
    }
    tr.appendChild(acts);
    return tr;
  }

  function openCorrection(row) {
    correcting = row;
    byId("correct-box").hidden = false;
    byId("correct-id").textContent = "#" + row.id + " — " + labelFor(row.category) + ", " + row.weightKg + " kg on " + row.on;
    byId("c-weight").value = row.weightKg;
    byId("c-reason").value = "";
    byId("c-mode").value = "replace";
    byId("correct-box").scrollIntoView({ block: "nearest" });
  }

  byId("c-cancel").addEventListener("click", function () {
    correcting = null;
    byId("correct-box").hidden = true;
  });

  byId("c-mode").addEventListener("change", function () {
    byId("c-weight").disabled = byId("c-mode").value === "void";
  });

  byId("correct-form").addEventListener("submit", function (event) {
    event.preventDefault();
    if (!correcting) return;
    var voiding = byId("c-mode").value === "void";
    var entry = {
      kind: correcting.kind,
      on: correcting.on,
      category: correcting.category,
      weightGrams: 0,
      supersedes: correcting.id,
      reason: byId("c-reason").value,
      void: voiding
    };
    if (correcting.kind === "handover") entry.receiver = correcting.receiver;
    if (!voiding) {
      try { entry.weightGrams = gramsFromKg(byId("c-weight").value); } catch (err) { return fail(err); }
    }
    appendEntry(entry).then(function () {
      correcting = null;
      byId("correct-box").hidden = true;
      byId("c-weight").disabled = false;
      return loadRegister();
    }).catch(fail);
  });

  byId("r-reload").addEventListener("click", loadRegister);
  byId("r-print").addEventListener("click", function () { window.print(); });

  /* ---------- handover records ---------- */

  function loadManifests() {
    return api("GET", "api/manifests").then(function (payload) {
      byId("manifest-notice").textContent = payload.notice;
      var box = byId("manifest-body");
      clear(box);
      byId("manifest-empty").hidden = payload.manifests.length > 0;
      payload.manifests.forEach(function (record) { box.appendChild(handoverCard(record)); });
    }).catch(fail);
  }

  function handoverCard(record) {
    var card = el("div", "handover");
    var h = el("h3", null, record.receiver.facility || "Collector not named");
    h.appendChild(el("span", "d", record.on + " · " + record.totalKg + " kg"));
    if (record.corrected) h.appendChild(el("span", "warnfix", "includes a correction"));
    card.appendChild(h);

    var table = el("table", "breakdown");
    var thead = el("thead");
    var hr = el("tr");
    ["Category", "Weight", "Register entries"].forEach(function (text, i) {
      hr.appendChild(el("th", i === 1 ? "num" : null, text));
    });
    thead.appendChild(hr);
    table.appendChild(thead);
    var tbody = el("tbody");
    record.lines.forEach(function (line) {
      var tr = el("tr");
      var td = el("td");
      td.appendChild(catChip(line.category));
      tr.appendChild(td);
      tr.appendChild(el("td", "num", line.weightKg + " kg"));
      tr.appendChild(el("td", "mono", line.entryIds.map(function (n) { return "#" + n; }).join(" ")));
      tbody.appendChild(tr);
    });
    var totalRow = el("tr");
    totalRow.appendChild(el("td", null, "Total"));
    totalRow.appendChild(el("td", "num", record.totalKg + " kg"));
    totalRow.appendChild(el("td", null, ""));
    tbody.appendChild(totalRow);
    table.appendChild(tbody);
    card.appendChild(table);

    card.appendChild(scheduleIVLabel(record.label));

    var links = el("p", "foot2");
    var download = el("a", null, "Download this handover record");
    download.href = "api/manifest.csv" + query({
      on: record.on, facility: record.receiver.facility, vehicle: record.receiver.vehicle
    });
    links.appendChild(download);
    card.appendChild(links);
    return card;
  }

  function scheduleIVLabel(label) {
    var box = el("div", "label4");
    box.appendChild(el("h4", null, "Label for transporting bio-medical waste bags or containers"));
    box.appendChild(el("p", "src", label.citation));

    var dl = el("dl");
    function row(key, value) {
      dl.appendChild(el("dt", null, key));
      var dd = el("dd", value ? null : "blank", value || "— not supplied —");
      dl.appendChild(dd);
    }
    row("Day · Month · Year", label.day + " · " + label.month + " · " + label.year);
    row("Date of generation", label.generationSpan || label.dateOfGeneration || "");
    row("Waste category", label.categories);
    row("Sender's name", label.senderName);
    row("Sender's address", label.senderAddress);
    row("Sender's phone", label.senderPhone);
    row("Sender's contact person", label.senderContact);
    row("Receiver's name", label.receiverName);
    row("Receiver's address", label.receiverAddress);
    row("Receiver's phone", label.receiverPhone);
    row("Receiver's contact person", label.receiverContact);
    row("In case of emergency please contact", label.emergency);
    box.appendChild(dl);
    box.appendChild(el("p", "n4", "Note: " + label.note));
    return box;
  }

  byId("m-reload").addEventListener("click", loadManifests);
  byId("m-print").addEventListener("click", function () { window.print(); });

  /* ---------- the annual return ---------- */

  function loadReturn() {
    var year = byId("ret-year").value;
    byId("ret-export").href = "api/return.csv" + query({ year: year });
    return api("GET", "api/return" + query({ year: year })).then(function (payload) {
      byId("return-notice").textContent = payload.formIV.notice;
      drawReturn(payload);
    }).catch(fail);
  }

  function drawReturn(payload) {
    var box = byId("return-body");
    clear(box);
    var ret = payload.return;

    var summary = el("div", "retsum");
    [[ret.totalGeneratedKg + " kg", "Generated"],
     [ret.totalHandedOverKg + " kg", "Handed over"],
     [ret.audit.entriesReplayed, "Entries replayed"],
     [ret.audit.corrections, "Corrections standing"]].forEach(function (pair) {
      var card = el("div", "c");
      card.appendChild(el("div", "n", pair[0]));
      card.appendChild(el("div", "l", pair[1]));
      summary.appendChild(card);
    });
    box.appendChild(summary);

    var balanced = ret.openingStockGrams + ret.totalGeneratedGrams - ret.totalHandedOverGrams === ret.closingStockGrams;
    box.appendChild(el("p", "balance " + (balanced ? "ok" : "bad"),
      (balanced ? "Balances: " : "DOES NOT BALANCE: ") +
      (ret.openingStockGrams / 1000).toFixed(3) + " kg on the premises at the start, plus " +
      ret.totalGeneratedKg + " kg generated, less " + ret.totalHandedOverKg + " kg handed over, leaves " +
      (ret.closingStockGrams / 1000).toFixed(3) + " kg at the end."));

    payload.sheet.forEach(function (section) {
      var card = el("div", "formsec" + (section.number === "4" ? " quant" : ""));
      var h = el("h3");
      h.appendChild(el("span", "n", section.number));
      h.appendChild(document.createTextNode(section.title));
      card.appendChild(h);
      var list = el("ul");
      section.items.forEach(function (item) {
        var li = el("li");
        li.appendChild(el("span", "q", item.number));
        li.appendChild(el("span", "k", item.label));
        li.appendChild(el("span", "v" + (item.missing || item.source === "not-held" || item.source === "not-applicable" ? " gap" : ""), item.value));
        if (item.note) li.appendChild(el("span", "why", item.note));
        list.appendChild(li);
      });
      card.appendChild(list);
      box.appendChild(card);
    });
  }

  byId("ret-run").addEventListener("click", loadReturn);
  byId("ret-year").addEventListener("change", loadReturn);
  byId("ret-print").addEventListener("click", function () { window.print(); });

  /* ---------- settings ---------- */

  var occupierFields = {
    "o-name": "name", "o-person": "authorisedPerson", "o-designation": "designation",
    "o-address": "address", "o-facility-address": "facilityAddress",
    "o-tel": "telephone", "o-fax": "fax", "o-email": "email", "o-website": "website",
    "o-gps": "gps", "o-ownership": "ownership", "o-auth": "authorisation",
    "o-valid": "validUntil", "o-consent": "consentValidUntil",
    "o-category": "category", "o-licence": "licenceNumber", "o-licence-expiry": "licenceExpiry",
    "o-storage": "onSiteStorage", "o-authority": "authority", "o-state": "state",
    "o-emergency": "emergency"
  };

  function fillSettings() {
    Object.keys(occupierFields).forEach(function (id) {
      byId(id).value = state.occupier[occupierFields[id]] || "";
    });
    byId("o-beds").value = state.occupier.beds || 0;
    byId("o-vehicles").value = state.occupier.vehicles || 0;
    byId("p-period").value = state.params.returnPeriod;
    byId("p-due-day").value = state.params.returnDueDay || 0;
    byId("p-due-month").value = String(state.params.returnDueMonth || 0);
    byId("p-retention").value = state.params.retentionYears || 0;
    byId("p-note").value = state.params.reportingNote || "";
  }

  byId("settings-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var occupier = {};
    Object.keys(occupierFields).forEach(function (id) {
      occupier[occupierFields[id]] = byId(id).value;
    });
    occupier.beds = parseInt(byId("o-beds").value, 10) || 0;
    occupier.vehicles = parseInt(byId("o-vehicles").value, 10) || 0;
    api("PUT", "api/settings", {
      occupier: occupier,
      params: {
        returnPeriod: byId("p-period").value,
        returnDueDay: parseInt(byId("p-due-day").value, 10) || 0,
        returnDueMonth: parseInt(byId("p-due-month").value, 10) || 0,
        retentionYears: parseInt(byId("p-retention").value, 10) || 0,
        reportingNote: byId("p-note").value
      }
    }).then(function (payload) {
      state = payload;
      drawState();
      flash("Settings saved.", "ok");
    }).catch(fail);
  });

  /* ---------- go ---------- */

  loadState().then(drawDay).catch(fail);
})();
