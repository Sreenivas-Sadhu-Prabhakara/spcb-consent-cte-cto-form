/* SPCB consent, Form V and hazardous-waste returns tracker — the local
 * interface.
 *
 * Every rule lives in the Go package behind /api: the consent standings, the
 * append-only ledger and its hash chain, the replay that produces every
 * quantity, the three form layouts and the DRAFT stamping. This file reads the
 * answers and draws them. It works nothing out for itself, so there is no
 * second copy of a quantity, a deadline or a form layout to drift out of step
 * with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a facility name, an authorisation number or a condition is whatever the
 * factory typed, and it goes into the page as text and never as markup. */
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

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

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

  /* An <option> with no explicit value submits its own label text, which is how
   * "— not recorded —" ends up in a register. Every option this file builds
   * gets its value set explicitly, and the Go side refuses anything it does not
   * know anyway. */
  function option(select, value, label) {
    var node = el("option", null, label);
    node.value = value;
    select.appendChild(node);
    return node;
  }

  function fillSelect(select, items, valueKey, labelKey, placeholder) {
    var current = select.value;
    clear(select);
    if (placeholder !== undefined) option(select, "", placeholder);
    (items || []).forEach(function (item) {
      option(select, String(item[valueKey]), String(item[labelKey]));
    });
    if (current) select.value = current;
  }

  var state = null;
  var activeTab = "cockpit";

  /* ---------- tabs ---------- */

  function showTab(name) {
    activeTab = name;
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].getAttribute("data-tab") === name ? "true" : "false");
    }
    ["cockpit", "consents", "manifest", "register", "returns", "vault", "settings"].forEach(function (id) {
      byId("panel-" + id).classList.toggle("on", id === name);
    });
    /* The dispatch and supersedes pickers are filled from the ledger, so the
     * movement form needs it loaded too — not just the register tab. */
    if (name === "register" || name === "manifest") loadLedger();
    if (name === "returns") loadReturn();
  }

  document.querySelectorAll(".tabs button").forEach(function (button) {
    button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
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
    byId("data-file").textContent = state.dataFile;
    byId("data-file").title = "Your register is stored at " + state.dataFile;

    fillSelect(byId("c-kind"), state.kinds, "code", "label");
    fillSelect(byId("e-unit"), state.units, "code", "label");

    var category = byId("c-category");
    clear(category);
    option(category, "", "— category not recorded —");
    (state.categories || []).forEach(function (item) { option(category, item.code, item.label); });

    var acts = byId("c-acts");
    clear(acts);
    (state.acts || []).forEach(function (act) {
      var label = el("label", "check");
      var input = el("input");
      input.type = "checkbox";
      input.value = act.code;
      input.setAttribute("data-act", act.code);
      label.appendChild(input);
      label.appendChild(el("span", null, act.label));
      acts.appendChild(label);
    });

    var facilities = byId("facility-list");
    clear(facilities);
    (state.facilities || []).forEach(function (f) {
      var node = el("option");
      node.value = f.facility;
      facilities.appendChild(node);
    });

    var years = (state.years || []).slice();
    if (!years.length) years = [new Date().getFullYear() - 1];
    var yearSelect = byId("r-year");
    /* The year the operator is looking at is kept across a redraw. Rebuilding
     * the list and letting the browser fall back to the first option would
     * silently move them to a different financial year — and the next thing
     * they do, a filing or a nil declaration, would land in the wrong one. */
    var chosenYear = yearSelect.value;
    clear(yearSelect);
    years.forEach(function (year) { option(yearSelect, String(year), year + "-" + String((year + 1) % 100).padStart(2, "0")); });
    if (chosenYear && years.indexOf(parseInt(chosenYear, 10)) >= 0) yearSelect.value = chosenYear;

    drawCockpit();
    drawConsents();
    drawParams();
    drawOccupier();
    drawDocuments();
  }

  /* ---------- cockpit ---------- */

  function drawCockpit() {
    var cockpit = state.cockpit || {};
    byId("cockpit-headline").textContent = cockpit.headline || "";

    var draft = byId("cockpit-draft");
    var blocking = cockpit.blocking || [];
    draft.hidden = blocking.length === 0;
    var list = byId("cockpit-blocking");
    clear(list);
    blocking.forEach(function (param) {
      var item = el("li");
      item.appendChild(el("span", "pname", param.id));
      item.appendChild(el("span", null, " — " + param.label + " is " + param.value + ". " + param.why));
      list.appendChild(item);
    });

    var counts = byId("cockpit-counts");
    clear(counts);
    [["overdue", "past their date"], ["unknown", "cannot be worked out"], ["due", "inside a reminder"],
     ["ahead", "in hand"], ["done", "recorded as filed"]].forEach(function (pair) {
      var n = (cockpit.counts && cockpit.counts[pair[0]]) || 0;
      var card = el("div", "c " + pair[0]);
      card.appendChild(el("div", "n", n));
      card.appendChild(el("div", "l", pair[1]));
      counts.appendChild(card);
    });

    drawChain(byId("cockpit-chain"), cockpit.chain);
    drawAlerts(cockpit.alerts || []);
  }

  function drawChain(node, chain) {
    if (!chain) { node.textContent = ""; return; }
    node.className = "chainline " + (chain.state || "");
    var text = "Manifest chain: " + (chain.state || "") + " — " + (chain.detail || "");
    if (chain.breakSeq) text += " (entry " + chain.breakSeq + ")";
    node.textContent = text;
  }

  function drawAlerts(alerts) {
    var body = byId("alerts-table").querySelector("tbody");
    clear(body);
    if (!alerts.length) {
      var empty = el("tr");
      var cell = el("td", null, "Nothing is recorded in this register yet. An empty register says nothing about this unit.");
      cell.colSpan = 4;
      empty.appendChild(cell);
      body.appendChild(empty);
      return;
    }
    alerts.forEach(function (alert) {
      var row = el("tr");

      var severity = el("td");
      severity.appendChild(el("span", "sev " + alert.severity, alert.severity));
      if (alert.draft) severity.appendChild(el("span", "draftflag", "DRAFT"));
      row.appendChild(severity);

      var what = el("td");
      what.appendChild(el("strong", null, alert.subject));
      what.appendChild(el("span", "sub2", alert.headline));
      row.appendChild(what);

      var due = el("td", "num");
      if (alert.dueKnown) {
        due.appendChild(el("span", null, alert.dueOn));
        if (alert.dueWeekend) due.appendChild(el("span", "sub2", "falls on a weekend — not moved"));
        if (alert.daysOver) due.appendChild(el("span", "sub2", alert.daysOver + " days ago"));
        else if (alert.daysLeft) due.appendChild(el("span", "sub2", alert.daysLeft + " days left"));
      } else {
        due.appendChild(el("span", null, "not known"));
      }
      row.appendChild(due);

      var from = el("td");
      from.appendChild(el("span", null, alert.dueText || ""));
      if (alert.parameter) {
        from.appendChild(el("span", "sub2", "parameter " + alert.parameter + " = " + alert.parameterValue +
          (alert.parameterConfirmed ? " · confirmed by the operator" : " · NOT CONFIRMED")));
      }
      if (alert.detail) from.appendChild(el("span", "sub2", alert.detail));
      row.appendChild(from);

      body.appendChild(row);
    });
  }

  /* ---------- consents ---------- */

  function drawConsents() {
    var body = byId("consents-table").querySelector("tbody");
    clear(body);
    var consents = state.consents || [];
    if (!consents.length) {
      var empty = el("tr");
      var cell = el("td", null, "No consent, authorisation or certificate recorded yet.");
      cell.colSpan = 5;
      empty.appendChild(cell);
      body.appendChild(empty);
      return;
    }
    consents.forEach(function (view) {
      var row = el("tr");

      var what = el("td");
      what.appendChild(el("strong", null, view.kindLabel));
      what.appendChild(el("span", "sub2", (view.number || "no number recorded") + " · " + (view.unit || "no unit recorded")));
      what.appendChild(el("span", "sub2", (view.actLabels || []).join(" · ") + " · " + view.categoryLabel));
      row.appendChild(what);

      var standing = el("td");
      standing.appendChild(el("span", "sev " + severityOf(view.standing.state), view.standing.state));
      if (view.standing.draft) standing.appendChild(el("span", "draftflag", "DRAFT"));
      standing.appendChild(el("span", "sub2", view.standing.headline));
      standing.appendChild(el("span", "sub2", view.standing.basis));
      if (view.standing.applyByKnown) {
        standing.appendChild(el("span", "sub2", "renewal application due by " + view.standing.applyBy));
      }
      row.appendChild(standing);

      row.appendChild(el("td", null, view.standing.conditionsNote));

      var renewal = el("td");
      renewal.appendChild(el("span", null, view.renewal.outcome || "none recorded"));
      if (view.standing.renewalNote) renewal.appendChild(el("span", "sub2", view.standing.renewalNote));
      row.appendChild(renewal);

      var actions = el("td");
      var pack = el("button", null, "Renewal pack");
      pack.type = "button";
      pack.addEventListener("click", function () { loadPack(view.id); });
      actions.appendChild(pack);
      var edit = el("button", null, "Correct");
      edit.type = "button";
      edit.addEventListener("click", function () { editConsent(view); });
      actions.appendChild(edit);
      var remove = el("button", null, "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "api/consents/" + view.id).then(function () {
          flash("Consent removed.", "ok");
          return loadState();
        }).catch(fail);
      });
      actions.appendChild(remove);
      row.appendChild(actions);

      body.appendChild(row);
    });
  }

  function severityOf(stateName) {
    if (stateName === "lapsed") return "overdue";
    if (stateName === "expiring") return "due";
    if (stateName === "unknown") return "unknown";
    return "ahead";
  }

  function conditionRow(condition) {
    var wrap = el("div", "cond");
    var ref = el("input"); ref.type = "text"; ref.placeholder = "4(a)"; ref.value = (condition && condition.ref) || "";
    ref.setAttribute("data-cond", "ref");
    var text = el("input"); text.type = "text"; text.placeholder = "what the condition says";
    text.value = (condition && condition.text) || ""; text.setAttribute("data-cond", "text");
    var due = el("input"); due.type = "date"; due.value = (condition && condition.dueOn) || "";
    due.setAttribute("data-cond", "dueOn");
    var evidence = el("input"); evidence.type = "text"; evidence.placeholder = "where the evidence is kept";
    evidence.value = (condition && condition.evidence) || ""; evidence.setAttribute("data-cond", "evidence");
    var drop = el("button", null, "×"); drop.type = "button";
    drop.addEventListener("click", function () { wrap.parentNode.removeChild(wrap); });
    [ref, text, due, evidence, drop].forEach(function (node) { wrap.appendChild(node); });
    return wrap;
  }

  byId("c-add-condition").addEventListener("click", function () {
    byId("c-conditions").appendChild(conditionRow(null));
    byId("c-conditions-recorded").checked = true;
  });

  function editConsent(view) {
    byId("c-id").value = view.id;
    byId("c-kind").value = view.kind;
    byId("c-number").value = view.number || "";
    byId("c-authority").value = view.authority || "";
    byId("c-unit").value = view.unit || "";
    byId("c-category").value = view.category || "";
    byId("c-capacity").value = view.capacity || "";
    byId("c-granted").value = view.grantedOn || "";
    byId("c-from").value = view.validFrom || "";
    byId("c-until").value = view.validUntil || "";
    byId("c-validity-note").value = view.validityNote || "";
    byId("c-document").value = view.documentRef || "";
    byId("c-note").value = view.note || "";
    byId("c-conditions-recorded").checked = !!view.conditionsRecorded;
    byId("c-renewal-outcome").value = (view.renewal && view.renewal.outcome) || "";
    byId("c-renewal-date").value = (view.renewal && view.renewal.appliedOn) || "";
    byId("c-renewal-ref").value = (view.renewal && view.renewal.applicationRef) || "";
    document.querySelectorAll("#c-acts input").forEach(function (input) {
      input.checked = (view.acts || []).indexOf(input.value) >= 0;
    });
    var box = byId("c-conditions");
    clear(box);
    (view.conditions || []).forEach(function (condition) { box.appendChild(conditionRow(condition)); });
    byId("c-submit").textContent = "Save the correction";
    showTab("consents");
    byId("consent-form").scrollIntoView({ block: "nearest" });
  }

  function resetConsentForm() {
    byId("consent-form").reset();
    byId("c-id").value = "";
    clear(byId("c-conditions"));
    byId("c-submit").textContent = "File this consent";
  }

  byId("c-reset").addEventListener("click", resetConsentForm);

  byId("consent-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    var acts = [];
    document.querySelectorAll("#c-acts input").forEach(function (input) {
      if (input.checked) acts.push(input.value);
    });
    var conditions = [];
    document.querySelectorAll("#c-conditions .cond").forEach(function (wrap) {
      conditions.push({
        ref: wrap.querySelector('[data-cond="ref"]').value,
        text: wrap.querySelector('[data-cond="text"]').value,
        dueOn: wrap.querySelector('[data-cond="dueOn"]').value,
        evidence: wrap.querySelector('[data-cond="evidence"]').value
      });
    });
    var payload = {
      kind: byId("c-kind").value,
      acts: acts,
      number: byId("c-number").value,
      authority: byId("c-authority").value,
      unit: byId("c-unit").value,
      category: byId("c-category").value,
      capacity: byId("c-capacity").value,
      grantedOn: byId("c-granted").value,
      validFrom: byId("c-from").value,
      validUntil: byId("c-until").value,
      validityNote: byId("c-validity-note").value,
      conditionsRecorded: byId("c-conditions-recorded").checked,
      conditions: conditions,
      documentRef: byId("c-document").value,
      renewal: {
        appliedOn: byId("c-renewal-date").value,
        applicationRef: byId("c-renewal-ref").value,
        acknowledgedOn: "",
        outcome: byId("c-renewal-outcome").value,
        note: ""
      },
      note: byId("c-note").value
    };
    var id = byId("c-id").value;
    var request = id ? api("PUT", "api/consents/" + id, payload) : api("POST", "api/consents", payload);
    request.then(function () {
      flash(id ? "Consent corrected." : "Consent filed.", "ok");
      resetConsentForm();
      return loadState();
    }).catch(fail);
  });

  /* ---------- renewal pack ---------- */

  function loadPack(id) {
    api("GET", "api/pack" + query({ consent: id })).then(function (pack) {
      byId("pack").hidden = false;
      byId("pack-notice").textContent = pack.notice;
      byId("pack-summary").textContent = pack.subject + " — " + pack.standing.headline +
        " · " + pack.held + " item(s) held, " + pack.missing + " not recorded in this register.";
      byId("pack-csv").href = "api/pack.csv" + query({ consent: id });
      var body = byId("pack-table").querySelector("tbody");
      clear(body);
      (pack.items || []).forEach(function (item) {
        var row = el("tr");
        row.appendChild(el("td", null, item.label));
        var where = el("td", item.held ? null : "mono");
        where.textContent = item.where;
        row.appendChild(where);
        row.appendChild(el("td", null, item.detail || ""));
        body.appendChild(row);
      });
      byId("pack").scrollIntoView({ block: "nearest" });
    }).catch(fail);
  }

  /* ---------- the manifest register ---------- */

  function entryKindChanged() {
    var kind = byId("e-kind").value;
    var answering = kind === "received" || kind === "returned";
    byId("e-dispatch-field").hidden = !answering;
    document.querySelectorAll(".dispatchonly").forEach(function (node) { node.hidden = answering; });
  }

  byId("e-kind").addEventListener("change", entryKindChanged);

  byId("e-correcting").addEventListener("change", function () {
    byId("e-correction-fields").hidden = !byId("e-correcting").checked;
  });

  function loadLedger() {
    return api("GET", "api/ledger").then(function (payload) {
      drawChain(byId("register-chain"), payload.chain);
      drawMovements(payload.movements || []);
      drawRows(payload.rows || []);
      fillDispatchPickers(payload);
      return payload;
    }).catch(fail);
  }

  function fillDispatchPickers(payload) {
    var dispatches = (payload.movements || []).map(function (m) {
      return { code: m.dispatchSeq, label: "#" + m.dispatchSeq + " · " + m.movementOn + " · " + m.wasteStream + " · " + quantityOf(m.dispatched) };
    });
    fillSelect(byId("e-dispatch"), dispatches, "code", "label", "— choose the dispatch —");

    var lines = (payload.rows || []).filter(function (row) { return row.stands; }).map(function (row) {
      return { code: row.seq, label: "#" + row.seq + " · " + row.kind + " · " + row.movementOn + " · " + row.quantityText };
    });
    fillSelect(byId("e-supersedes"), lines, "code", "label", "— choose the line —");
  }

  function quantityOf(qty) {
    if (!qty || !qty.unit) return "—";
    return qty.thousandths / 1000 + " " + qty.unit;
  }

  function drawMovements(movements) {
    var body = byId("movements-table").querySelector("tbody");
    clear(body);
    if (!movements.length) {
      var empty = el("tr");
      var cell = el("td", null, "No consignment recorded. That is a statement about this register, not about this unit: it does not mean no hazardous waste was generated.");
      cell.colSpan = 7;
      empty.appendChild(cell);
      body.appendChild(empty);
      return;
    }
    movements.forEach(function (m) {
      var row = el("tr");
      var head = el("td");
      head.appendChild(el("strong", null, "#" + m.dispatchSeq));
      head.appendChild(el("span", "sub2", m.movementOn));
      head.appendChild(el("span", "sub2", (m.manifestNo || "no manifest number") + " · " + (m.consignmentRef || "no consignment ref")));
      row.appendChild(head);

      var what = el("td");
      what.appendChild(el("span", null, m.wasteStream));
      what.appendChild(el("span", "sub2", m.facility + " · " + (m.facilityAuth || "no authorisation recorded")));
      row.appendChild(what);

      row.appendChild(el("td", "num", m.dispatched.thousandths / 1000 + " " + m.dispatched.unit));
      row.appendChild(el("td", "num", m.acknowledged.thousandths / 1000 + " " + m.acknowledged.unit));
      row.appendChild(el("td", "num", m.returned.thousandths / 1000 + " " + m.returned.unit));
      row.appendChild(el("td", null, m.status));

      var print = el("td");
      var button = el("button", null, "Form 10");
      button.type = "button";
      button.addEventListener("click", function () { showSheet("form10", { seq: m.dispatchSeq }); });
      print.appendChild(button);
      row.appendChild(print);

      body.appendChild(row);
    });
  }

  function drawRows(rows) {
    var body = byId("ledger-table").querySelector("tbody");
    clear(body);
    rows.forEach(function (row) {
      var tr = el("tr", row.stands ? null : "dead");
      tr.appendChild(el("td", "num", row.seq));
      tr.appendChild(el("td", null, row.status));
      tr.appendChild(el("td", "num", row.movementOn));
      var written = el("td", "mono", (row.recordedAt || "").slice(0, 10));
      if (row.writtenUpLate) written.appendChild(el("span", "sub2", "written up after the day it records"));
      tr.appendChild(written);
      tr.appendChild(el("td", null, row.kind));
      var waste = el("td", null, row.wasteStream || "");
      if (row.reason) waste.appendChild(el("span", "sub2", "reason: " + row.reason));
      if (row.note) waste.appendChild(el("span", "sub2", row.note));
      tr.appendChild(waste);
      tr.appendChild(el("td", "num qty", row.quantityText));
      tr.appendChild(el("td", null, row.facility || ""));
      tr.appendChild(el("td", "mono", (row.hash || "").slice(0, 12)));
      body.appendChild(tr);
    });
  }

  byId("entry-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    var kind = byId("e-kind").value;
    var correcting = byId("e-correcting").checked;
    var voiding = correcting && byId("e-void").value === "void";
    var payload = {
      kind: kind,
      movementOn: byId("e-date").value,
      consignmentRef: byId("e-consignment").value,
      manifestNo: byId("e-manifest").value,
      wasteStream: byId("e-waste").value,
      scheduleRef: byId("e-schedule").value,
      quantity: { thousandths: 0, unit: byId("e-unit").value },
      containers: parseInt(byId("e-containers").value, 10) || 0,
      physicalForm: byId("e-form").value,
      packaging: byId("e-packaging").value,
      specialHandling: byId("e-handling").value,
      transporter: byId("e-transporter").value,
      transporterAuth: byId("e-transporter-auth").value,
      vehicle: byId("e-vehicle").value,
      vehicleType: byId("e-vehicle-type").value,
      facility: byId("e-facility").value,
      facilityAuth: byId("e-facility-auth").value,
      dispatchSeq: 0,
      supersedes: correcting ? (parseInt(byId("e-supersedes").value, 10) || 0) : 0,
      reason: correcting ? byId("e-reason").value : "",
      void: voiding,
      note: byId("e-note").value,
      by: byId("e-by").value
    };
    if (kind === "received" || kind === "returned") {
      payload.dispatchSeq = parseInt(byId("e-dispatch").value, 10) || 0;
    }
    /* The quantity is sent as exact thousandths of its unit, parsed from the
     * typed string in integers — the Go side parses it the same way and is the
     * one that is tested. A void carries no quantity at all. */
    var typed = (byId("e-quantity").value || "").trim();
    if (!voiding) {
      var parsed = parseExact(typed);
      if (parsed === null) {
        fail(new Error('"' + typed + '" is not a quantity: use up to three decimal places, in the unit you chose.'));
        return;
      }
      payload.quantity.thousandths = parsed;
    }
    api("POST", "api/entry", payload).then(function () {
      flash("Line written. It cannot be edited or deleted — correct it with a new line if it is wrong.", "ok");
      byId("entry-form").reset();
      byId("e-correction-fields").hidden = true;
      entryKindChanged();
      return loadState().then(loadLedger);
    }).catch(fail);
  });

  /* parseExact turns "1.25" into 1250 without touching a float, the same way
   * the Go side does. It returns null for anything that is not a quantity. */
  function parseExact(raw) {
    if (!/^\d+(\.\d{1,3})?$/.test(raw)) return null;
    var parts = raw.split(".");
    var frac = (parts[1] || "") + "000";
    return parseInt(parts[0], 10) * 1000 + parseInt(frac.slice(0, 3), 10);
  }

  /* ---------- returns and worksheets ---------- */

  function loadReturn() {
    var year = byId("r-year").value;
    if (!year) return Promise.resolve();
    return api("GET", "api/return" + query({ year: year })).then(function (ret) {
      drawReturnHead(ret);
      return ret;
    }).catch(fail);
  }

  function drawReturnHead(ret) {
    var head = byId("return-head");
    clear(head);

    var basis = el("p", "basis" + (ret.contradiction ? " bad" : ""), ret.basis);
    head.appendChild(basis);
    if (ret.contradiction) head.appendChild(el("p", "basis bad", ret.contradiction));

    var due = el("p", "hint", ret.dueNote);
    head.appendChild(due);

    if (ret.draft) {
      var draft = el("div", "draftbox");
      draft.appendChild(el("p", null, "DRAFT — this return rests on a parameter nobody has confirmed, and must not be filed as it stands."));
      var list = el("ul");
      (ret.draftBecause || []).forEach(function (param) {
        list.appendChild(el("li", null, param.label + " = " + param.value + ". " + param.why));
      });
      draft.appendChild(list);
      head.appendChild(draft);
    }

    var counts = el("div", "counts");
    [["dispatched", ret.dispatched], ["acknowledged", ret.acknowledged],
     ["returned by the facility", ret.returned], ["neither acknowledged nor returned", ret.outstanding]].forEach(function (pair) {
      var card = el("div", "c");
      var lines = pair[1] || [];
      card.appendChild(el("div", "n", lines.length ? lines.map(function (q) {
        return q.thousandths / 1000 + " " + q.unit;
      }).join(" + ") : "nothing recorded"));
      card.appendChild(el("div", "l", pair[0]));
      counts.appendChild(card);
    });
    head.appendChild(counts);

    var audit = ret.audit || {};
    head.appendChild(el("p", "hint", "Replayed " + (audit.entriesReplayed || 0) + " standing line(s): " +
      (audit.corrections || 0) + " correction(s), " + (audit.superseded || 0) + " superseded, " +
      (audit.voided || 0) + " void, " + (audit.writtenUpLate || 0) + " written up after the day they record. " +
      (audit.chain || "")));

    var declaration = ret.declaration || {};
    var box = byId("declaration-state");
    clear(box);
    if (declaration.declared && declaration.declaration) {
      box.appendChild(el("p", null, "A declaration stands for this period: " + (declaration.declaration.by || "somebody unnamed") +
        " declared on " + (declaration.declaration.on || "a date nobody recorded") + " that no hazardous waste was generated. " +
        (declaration.declaration.statement || "")));
    } else {
      box.appendChild(el("p", null, "No declaration stands for this period. The register holding no manifest is not a declaration."));
    }
    (declaration.history || []).forEach(function (item) {
      box.appendChild(el("p", "sub2", (item.withdraws ? "WITHDRAWN: " : "declared: ") + (item.by || "unnamed") +
        " on " + (item.on || "no date") + " — " + (item.statement || item.reason || "")));
    });
  }

  byId("r-year").addEventListener("change", function () {
    loadReturn();
    if (!byId("sheet").hidden) byId("r-show").click();
  });

  byId("r-show").addEventListener("click", function () {
    showSheet(byId("r-form").value, { year: byId("r-year").value });
  });

  function showSheet(form, params) {
    var request = Object.assign({ form: form }, params);
    api("GET", "api/sheet" + query(request)).then(function (sheet) {
      byId("sheet").hidden = false;
      byId("sheet-title").textContent = sheet.title + " — " + sheet.period;
      byId("sheet-notice").textContent = sheet.notice;
      byId("sheet-citation").textContent = "The form cites itself as: " + sheet.citation;
      byId("sheet-source").textContent = "Field list read from: " + sheet.fieldSource;
      byId("sheet-unit").hidden = !sheet.unitNotice;
      byId("sheet-unit").textContent = sheet.unitNotice || "";
      byId("sheet-basis").textContent = sheet.basis || "";
      byId("sheet-basis").className = "basis" + (sheet.contradiction ? " bad" : "");
      byId("sheet-csv").href = "api/sheet.csv" + query(request);

      var draft = byId("sheet-draft");
      clear(draft);
      draft.hidden = !sheet.draft;
      if (sheet.draft) {
        draft.appendChild(el("p", null, "DRAFT — a figure on this sheet came from a parameter nobody has confirmed."));
        var list = el("ul");
        (sheet.draftBecause || []).forEach(function (param) {
          list.appendChild(el("li", null, param.label + " = " + param.value + ". " + param.why));
        });
        draft.appendChild(list);
      }

      var sections = byId("sheet-sections");
      clear(sections);
      (sheet.sections || []).forEach(function (section) {
        var box = el("div", "formsec");
        var heading = el("h4");
        heading.appendChild(el("span", "n", section.number));
        heading.appendChild(el("span", null, section.title));
        box.appendChild(heading);
        if (section.prose) box.appendChild(el("p", "prose", section.prose));
        if ((section.items || []).length) {
          var list = el("ul");
          section.items.forEach(function (item) {
            var line = el("li");
            line.appendChild(el("span", "q", item.number));
            line.appendChild(el("span", "k", item.label));
            var valueClass = "v";
            if (item.missing) valueClass += " gap";
            else if (item.origin === "not-held" || item.origin === "not-applicable") valueClass += " away";
            line.appendChild(el("span", valueClass, item.value));
            if (item.note) line.appendChild(el("span", "why", item.note));
            list.appendChild(line);
          });
          box.appendChild(list);
        }
        sections.appendChild(box);
      });
      showTab("returns");
      byId("sheet").scrollIntoView({ block: "nearest" });
    }).catch(fail);
  }

  byId("filing-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    api("POST", "api/filing", {
      form: byId("f-form").value,
      financialYear: parseInt(byId("r-year").value, 10),
      filedOn: byId("f-date").value,
      reference: byId("f-ref").value,
      by: byId("f-by").value,
      note: byId("f-note").value
    }).then(function () {
      flash("Filing recorded. This records what you typed; it cannot confirm that a Board received anything.", "ok");
      byId("filing-form").reset();
      return loadState().then(loadReturn);
    }).catch(fail);
  });

  byId("declaration-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    var withdrawing = byId("d-action").value === "withdraw";
    api("POST", "api/declaration", {
      financialYear: parseInt(byId("r-year").value, 10),
      withdraws: withdrawing,
      by: byId("d-by").value,
      on: byId("d-on").value,
      statement: withdrawing ? "" : byId("d-statement").value,
      reason: withdrawing ? byId("d-statement").value : ""
    }).then(function () {
      flash(withdrawing ? "Declaration withdrawn. Both it and the withdrawal stay in the file." : "Declaration recorded.", "ok");
      byId("declaration-form").reset();
      return loadState().then(loadReturn);
    }).catch(fail);
  });

  /* ---------- the vault ---------- */

  function drawDocuments() {
    var body = byId("documents-table").querySelector("tbody");
    clear(body);
    var documents = state.documents || [];
    if (!documents.length) {
      var empty = el("tr");
      var cell = el("td", null, "Nothing in the vault yet. An empty vault means no reference is recorded — not that no paper exists.");
      cell.colSpan = 5;
      empty.appendChild(cell);
      body.appendChild(empty);
      return;
    }
    documents.forEach(function (document_) {
      var row = el("tr");
      row.appendChild(el("td", null, document_.name));
      row.appendChild(el("td", "mono", document_.ref));
      row.appendChild(el("td", "num", document_.issuedOn || ""));
      row.appendChild(el("td", null, document_.note || ""));
      var actions = el("td");
      var remove = el("button", null, "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "api/documents/" + document_.id).then(function () {
          flash("Reference removed from the vault. The paper itself was never here.", "ok");
          return loadState();
        }).catch(fail);
      });
      actions.appendChild(remove);
      row.appendChild(actions);
      body.appendChild(row);
    });
  }

  byId("document-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    api("POST", "api/documents", {
      name: byId("v-name").value,
      ref: byId("v-ref").value,
      issuedOn: byId("v-issued").value,
      note: byId("v-note").value
    }).then(function () {
      flash("Reference added.", "ok");
      byId("document-form").reset();
      return loadState();
    }).catch(fail);
  });

  /* ---------- parameters and the unit ---------- */

  function paramCard(param, fields) {
    var box = el("div", "param" + (param.confirmed ? " confirmed" : ""));
    var heading = el("h4", null, param.label);
    heading.appendChild(el("span", "pid", "  " + param.id));
    box.appendChild(heading);
    box.appendChild(el("p", "state", param.confirmed
      ? "confirmed by " + (param.by || "somebody unnamed") + (param.on ? " on " + param.on : "")
      : "NOT CONFIRMED — " + param.why));
    box.appendChild(el("p", "src", param.source));
    var grid = el("div", "fields");
    fields.forEach(function (node) { grid.appendChild(node); });
    box.appendChild(grid);
    return box;
  }

  function labelled(labelText, input) {
    var field = el("div", "field");
    var label = el("label", null, labelText);
    label.setAttribute("for", input.id);
    field.appendChild(label);
    var wrap = el("div", "inp");
    wrap.appendChild(input);
    field.appendChild(wrap);
    return field;
  }

  function input(id, type, value) {
    var node = el("input");
    node.id = id;
    node.type = type;
    node.value = value === undefined || value === null ? "" : String(value);
    return node;
  }

  function confirmFields(prefix, param) {
    var tick = el("input");
    tick.type = "checkbox";
    tick.id = prefix + "-confirmed";
    tick.checked = !!param.confirmed;
    var check = el("div", "field");
    var label = el("label", "check");
    label.appendChild(tick);
    label.appendChild(el("span", null, "I have checked this against the current rules or my own consent order"));
    check.appendChild(label);
    return [check, labelled("Checked by", input(prefix + "-by", "text", param.by)),
      labelled("Checked on", input(prefix + "-on", "date", param.on))];
  }

  function drawParams() {
    var grid = byId("param-grid");
    clear(grid);
    var params = state.params || {};

    (state.paramStates || []).forEach(function (param) {
      if (param.id.indexOf("category.") === 0) return;
      var fields;
      if (param.id === "formVDue" || param.id === "form4Due") {
        var deadline = param.id === "formVDue" ? params.formVDue : params.form4Due;
        var day = input(param.id + "-day", "number", deadline.day || 0);
        day.min = 0; day.max = 31;
        var month = el("select");
        month.id = param.id + "-month";
        option(month, "0", "— not set —");
        ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"]
          .forEach(function (name, index) { option(month, String(index + 1), name); });
        month.value = String(deadline.month || 0);
        var monthField = el("div", "field");
        var monthLabel = el("label", null, "Month");
        monthLabel.setAttribute("for", month.id);
        monthField.appendChild(monthLabel);
        monthField.appendChild(month);
        fields = [labelled("Day", day), monthField].concat(confirmFields(param.id, param));
      } else {
        var days = input(param.id + "-value", "number", params.renewalLeadDays.value || 0);
        days.min = 0;
        fields = [labelled("Days before expiry", days)].concat(confirmFields(param.id, param));
      }
      var sourceField = el("div", "field");
      var sourceLabel = el("label", null, "Your own citation for this figure");
      var sourceInput = el("textarea");
      sourceInput.id = param.id + "-source";
      sourceInput.value = param.source || "";
      sourceLabel.setAttribute("for", sourceInput.id);
      sourceField.appendChild(sourceLabel);
      sourceField.appendChild(sourceInput);
      fields.push(sourceField);
      grid.appendChild(paramCard(param, fields));
    });

    var categories = byId("category-grid");
    clear(categories);
    (state.paramStates || []).forEach(function (param) {
      if (param.id.indexOf("category.") !== 0) return;
      var name = param.id.slice("category.".length);
      var criteria = el("textarea");
      criteria.id = "cat-" + name + "-criteria";
      criteria.value = (params.categories || []).reduce(function (found, item) {
        return item.name === name ? (item.criteria || "") : found;
      }, "");
      var field = el("div", "field");
      var label = el("label", null, "The criterion, copied from the directions in force or your own order");
      label.setAttribute("for", criteria.id);
      field.appendChild(label);
      field.appendChild(criteria);
      categories.appendChild(paramCard(param, [field].concat(confirmFields("cat-" + name, param))));
    });

    byId("p-note").value = params.filingNote || "";
  }

  byId("params-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    var params = JSON.parse(JSON.stringify(state.params));
    ["formVDue", "form4Due"].forEach(function (id) {
      params[id].day = parseInt(byId(id + "-day").value, 10) || 0;
      params[id].month = parseInt(byId(id + "-month").value, 10) || 0;
      params[id].source = byId(id + "-source").value;
      params[id].confirmed = byId(id + "-confirmed").checked;
      params[id].confirmedBy = byId(id + "-by").value;
      params[id].confirmedOn = byId(id + "-on").value;
    });
    params.renewalLeadDays.value = parseInt(byId("renewalLeadDays-value").value, 10) || 0;
    params.renewalLeadDays.source = byId("renewalLeadDays-source").value;
    params.renewalLeadDays.confirmed = byId("renewalLeadDays-confirmed").checked;
    params.renewalLeadDays.confirmedBy = byId("renewalLeadDays-by").value;
    params.renewalLeadDays.confirmedOn = byId("renewalLeadDays-on").value;
    params.categories = (params.categories || []).map(function (category) {
      var prefix = "cat-" + category.name;
      category.criteria = byId(prefix + "-criteria").value;
      category.confirmed = byId(prefix + "-confirmed").checked;
      category.confirmedBy = byId(prefix + "-by").value;
      category.confirmedOn = byId(prefix + "-on").value;
      return category;
    });
    params.filingNote = byId("p-note").value;

    api("PUT", "api/settings", { params: params }).then(function (payload) {
      state = payload;
      drawState();
      flash("Parameters saved.", "ok");
    }).catch(fail);
  });

  var occupierFields = {
    "o-name": "name", "o-address": "address", "o-phone": "phone", "o-fax": "fax", "o-email": "email",
    "o-person": "authorisedPerson", "o-designation": "designation", "o-primary": "industryPrimary",
    "o-secondary": "industrySecondary", "o-products": "products", "o-capacity": "capacity",
    "o-year": "yearEstablished", "o-board": "board", "o-state": "state"
  };

  function drawOccupier() {
    Object.keys(occupierFields).forEach(function (id) {
      byId(id).value = state.occupier[occupierFields[id]] || "";
    });
    byId("o-last").value = state.occupier.lastStatementOn || "";
  }

  byId("occupier-form").addEventListener("submit", function (event) {
    event.preventDefault();
    flash("");
    var occupier = {};
    Object.keys(occupierFields).forEach(function (id) {
      occupier[occupierFields[id]] = byId(id).value;
    });
    occupier.lastStatementOn = byId("o-last").value;
    api("PUT", "api/settings", { occupier: occupier }).then(function (payload) {
      state = payload;
      drawState();
      flash("The unit's details are saved.", "ok");
    }).catch(fail);
  });

  /* ---------- go ---------- */

  entryKindChanged();
  showTab(activeTab);
  loadState().then(loadLedger).catch(fail);
})();
