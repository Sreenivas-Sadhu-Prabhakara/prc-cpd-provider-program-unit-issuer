/* CPD Program & Unit Issuer — the local interface.
 *
 * Every rule lives in the Go package behind /api: eligibility, units, numbering,
 * deadlines. This file draws the answers and works nothing out for itself.
 * It builds the page with createElement and textContent only: a name or a note
 * is whatever somebody typed, and it goes in as text, never as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function add(parent) { for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]); return parent; }
  var uid = 0;
  function field(labelText, input, wide) {
    var f = el("div", "field" + (wide ? " wide" : ""));
    if (!input.id) input.id = "f" + (++uid);
    var l = el("label", null, labelText); l.htmlFor = input.id;
    return add(f, l, input);
  }
  function input(type, value, attrs) {
    var i = el("input"); i.type = type;
    if (value !== undefined && value !== null) i.value = value;
    if (attrs) Object.keys(attrs).forEach(function (k) { i.setAttribute(k, attrs[k]); });
    return i;
  }
  function select(options, value) {
    var s = el("select");
    options.forEach(function (o) {
      var opt = el("option", null, o[1]); opt.value = o[0];
      if (o[0] === value) opt.selected = true;
      s.appendChild(opt);
    });
    return s;
  }
  function button(text, cls, fn) {
    var b = el("button", cls || "small", text); b.type = "button";
    b.addEventListener("click", fn);
    return b;
  }
  function kv(dl, k, v) { var d = el("div"); add(d, el("dt", null, k), el("dd", null, v)); dl.appendChild(d); }
  function list(items, cls) { var u = el("ul", cls); items.forEach(function (t) { u.appendChild(el("li", null, t)); }); return u; }
  function hm(min) { return Math.floor(min / 60) + "h " + String(min % 60).padStart(2, "0") + "m"; }
  // "4.00" -> "4", "4.50" -> "4.5", "10.00" -> "10": trims decimals only.
  function units(u) { return String(u).replace(/\.(\d*?)0+$/, ".$1").replace(/\.$/, ""); }
  function chip(text, colour) { return el("span", "chip " + (colour || ""), text); }

  function flash(msg, level) {
    var b = byId("flash");
    b.textContent = msg || "";
    if (level) b.setAttribute("data-level", level); else b.removeAttribute("data-level");
    b.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) { var e = new Error((p && p.error) || ("the tool returned " + res.status)); e.status = res.status; e.affected = p && p.affected; throw e; }
        return p;
      });
    });
  }

  // A save that would leave issued certificates differing from the records
  // comes back 409 with the list. Show it and send again only if confirmed.
  function saveConfirming(method, path, body) {
    return api(method, path, body).catch(function (e) {
      if (e.status !== 409 || !e.affected) throw e;
      var lines = e.affected.map(function (a) { return a.number + ": " + a.why.join("; "); });
      var ok = window.confirm(e.message + "\n\n" + lines.join("\n") + "\n\nSave anyway? Those certificates keep what they printed and will be flagged until you revoke or reissue them.");
      if (!ok) throw new Error("Not saved. " + lines.join(" · "));
      body.confirmStale = true;
      return api(method, path, body);
    });
  }

  /* ---------- state ---------- */
  var S = null;      // /api/state
  var V = null;      // /api/program for the picked program
  var curId = "";
  var editing = null; // program being edited in the form (a copy)
  var editPerson = "";

  function profOptions(blank) {
    var o = S.professions.map(function (p) { return [p.code, p.code + " · " + p.name]; });
    if (blank) o.unshift(["", blank]);
    return o;
  }

  function load() {
    return api("GET", "api/state").then(function (s) {
      S = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      byId("today").textContent = s.today;
      byId("prof-source").textContent = s.professionSource + " " + s.professions.map(function (p) { return p.code + " " + p.name; }).join(" · ");
      drawPicker(); drawProvider(); drawRules(); drawStale();
      if (curId && !s.programs.some(function (p) { return p.id === curId; })) curId = "";
      if (!curId && s.programs.length) curId = s.programs[s.programs.length - 1].id;
      byId("program-pick").value = curId;
      return loadProgram();
    }).catch(fail);
  }

  function loadProgram() {
    if (!curId) { V = null; editing = blankProgram(); drawAll(); return Promise.resolve(); }
    return api("GET", "api/program?id=" + encodeURIComponent(curId)).then(function (v) {
      V = v; editing = JSON.parse(JSON.stringify(v.program)); drawAll();
    });
  }

  function drawAll() { drawProgramForm(); drawPack(); drawPeople(); drawCerts(); drawReport(); }

  function blankProgram() {
    return { id: "", title: "", nature: "", mode: "", venue: "", address: "", onlineLink: "", description: "",
      learningOutcomes: [], targetParticipants: 0, feeCentavos: "", sessions: [], topics: [], resourcePersons: [],
      accreditations: [], checklist: {}, executiveSummary: "", proceedings: "" };
  }

  function drawPicker() {
    var s = byId("program-pick"); clear(s);
    var o = el("option", null, "— a new program —"); o.value = ""; s.appendChild(o);
    S.programs.forEach(function (p) {
      var opt = el("option", null, p.title + (p.dates.length ? " · " + p.dates[0] : ""));
      opt.value = p.id; s.appendChild(opt);
    });
  }
  byId("program-pick").addEventListener("change", function (e) { curId = e.target.value; flash(""); loadProgram().catch(fail); });

  function drawStale() {
    var b = byId("stale-banner"); clear(b);
    b.hidden = !S.stale.length;
    if (!S.stale.length) return;
    add(b, el("strong", null, S.stale.length + " issued certificate(s) no longer match the records."),
      el("span", null, " They still say what they printed. Revoke or reissue each one under Certificates."),
      list(S.stale.map(function (x) { return x.number + ": " + x.why.join("; "); })));
  }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  tabs.forEach(function (b) {
    b.addEventListener("click", function () {
      tabs.forEach(function (x) {
        var on = x === b;
        x.setAttribute("aria-pressed", on ? "true" : "false");
        byId("panel-" + x.getAttribute("data-tab")).hidden = !on;
      });
    });
  });

  /* ---------- program form ---------- */
  function drawProgramForm() {
    var g = editing;
    byId("g-title").value = g.title;
    fillSelect(byId("g-nature"), [["", "— choose —"]].concat(S.activityTypes.map(function (t) { return [t, t]; })), g.nature);
    fillSelect(byId("g-mode"), [["", "— choose —"]].concat(S.modes.map(function (t) { return [t, t]; })), g.mode);
    byId("g-venue").value = g.venue; byId("g-address").value = g.address; byId("g-link").value = g.onlineLink;
    byId("g-desc").value = g.description; byId("g-outcomes").value = g.learningOutcomes.join("\n");
    byId("g-target").value = g.targetParticipants || "";
    byId("g-fee").value = g.feeCentavos === "0.00" ? "" : g.feeCentavos;
    drawLines("g-sessions", g.sessions, sessionLine);
    drawLines("g-topics", g.topics, topicLine);
    drawLines("g-people", g.resourcePersons, personLine);
    drawLines("g-accs", g.accreditations, accLine);
    var ck = byId("g-checklist"); clear(ck);
    S.checklist.forEach(function (item) {
      var i = input("text", g.checklist[item.key] || "", { placeholder: "where the document is kept" });
      i.dataset.key = item.key;
      var label = item.text + (item.template ? " (PRC template)" : "") + (item.onlyIf ? " — only if " + (item.onlyIf === "online" ? "online" : "a resource person is foreign") : "");
      ck.appendChild(field(label, i));
    });
  }
  function fillSelect(s, options, value) {
    clear(s);
    options.forEach(function (o) { var opt = el("option", null, o[1]); opt.value = o[0]; if (o[0] === value) opt.selected = true; s.appendChild(opt); });
  }
  function drawLines(id, items, make) {
    var box = byId(id); clear(box);
    items.forEach(function (item, i) { box.appendChild(make(item, i, items)); });
    if (!items.length) box.appendChild(el("p", "empty", "None yet."));
  }
  function remover(items, i, id, make) {
    return button("Remove", "small danger", function () { readForm(); items.splice(i, 1); drawLines(id, items, make); });
  }

  function sessionLine(s, i, items) {
    var line = el("div", "line"); line.dataset.id = s.id || "";
    var d = input("date", s.date); d.dataset.k = "date";
    var a = input("time", s.start || "08:00"); a.dataset.k = "start";
    var b = input("time", s.end || "12:00"); b.dataset.k = "end";
    return add(line, field("Date", d), field("Starts", a), field("Ends", b), add(el("div", "acts"), remover(items, i, "g-sessions", sessionLine)));
  }
  function topicLine(t, i, items) {
    var line = el("div", "line");
    var a = input("text", t.title); a.dataset.k = "title";
    var m = input("number", t.minutes || "", { min: "1", step: "1" }); m.dataset.k = "minutes";
    var p = input("text", t.resourcePerson); p.dataset.k = "resourcePerson";
    return add(line, field("Topic", a), field("Minutes", m), field("Resource person", p), add(el("div", "acts"), remover(items, i, "g-topics", topicLine)));
  }
  function personLine(p, i, items) {
    var line = el("div", "line");
    var n = input("text", p.name); n.dataset.k = "name";
    var l = input("text", p.licence, { inputmode: "numeric" }); l.dataset.k = "licence";
    var pr = select(profOptions("— not a registered professional —"), p.profession); pr.dataset.k = "profession";
    var r = input("text", p.resumeRef, { placeholder: "where the resume is kept" }); r.dataset.k = "resumeRef";
    var f = input("checkbox"); f.checked = !!p.foreign; f.dataset.k = "foreign"; if (!f.id) f.id = "f" + (++uid);
    var fl = el("label", "check"); fl.htmlFor = f.id; add(fl, f, document.createTextNode("Foreign national"));
    return add(line, field("Name", n), field("PRC licence no.", l), field("Profession", pr), field("Resume", r), add(el("div", "acts"), fl, remover(items, i, "g-people", personLine)));
  }
  function accLine(a, i, items) {
    var line = el("div", "line");
    var pr = select(profOptions("— choose —"), a.profession); pr.dataset.k = "profession";
    var pu = input("text", a.proposedUnits === "0.00" ? "" : a.proposedUnits, { inputmode: "decimal" }); pu.dataset.k = "proposedUnits";
    var st = select([["draft", "draft"], ["submitted", "submitted to CPDAS"], ["provisional", "provisionally approved"], ["approved", "approved"], ["disapproved", "disapproved"]], a.status || "draft"); st.dataset.k = "status";
    var no = input("text", a.number); no.dataset.k = "number";
    var au = input("text", a.approvedUnits === "0.00" ? "" : a.approvedUnits, { inputmode: "decimal" }); au.dataset.k = "approvedUnits";
    var on = input("date", a.approvedOn); on.dataset.k = "approvedOn";
    add(line, field("Profession", pr), field("Units you propose", pu), field("Status", st), field("PRC accreditation no.", no), field("Units PRC approved", au), field("Approved on", on));
    var cover = el("p", "hint wide", a.approvedDates && a.approvedDates.length ? "The approval covers " + a.approvedDates.join(", ") + "." : "When saved as approved, the approval is taken to cover the dates as they stand.");
    line.appendChild(cover);
    var acts = el("div", "acts wide");
    if (a.approvedDates && a.approvedDates.length) {
      acts.appendChild(button("PRC approved a change of dates: cover the current dates", "small", function () {
        readForm(); items[i].approvedDates = []; flash("Save the program to record the approval against the current dates.", "ok"); drawLines("g-accs", items, accLine);
      }));
    }
    acts.appendChild(remover(items, i, "g-accs", accLine));
    line.appendChild(acts);
    return line;
  }

  function readLines(id, items) {
    Array.prototype.forEach.call(byId(id).querySelectorAll(".line"), function (line, i) {
      Array.prototype.forEach.call(line.querySelectorAll("[data-k]"), function (inp) {
        var k = inp.dataset.k;
        items[i][k] = inp.type === "checkbox" ? inp.checked : (k === "minutes" ? parseInt(inp.value, 10) || 0 : inp.value);
      });
    });
  }
  function readForm() {
    var g = editing;
    g.title = byId("g-title").value; g.nature = byId("g-nature").value; g.mode = byId("g-mode").value;
    g.venue = byId("g-venue").value; g.address = byId("g-address").value; g.onlineLink = byId("g-link").value;
    g.description = byId("g-desc").value;
    g.learningOutcomes = byId("g-outcomes").value.split("\n");
    g.targetParticipants = parseInt(byId("g-target").value, 10) || 0;
    g.feeCentavos = byId("g-fee").value;
    readLines("g-sessions", g.sessions); readLines("g-topics", g.topics);
    readLines("g-people", g.resourcePersons); readLines("g-accs", g.accreditations);
    g.checklist = {};
    Array.prototype.forEach.call(byId("g-checklist").querySelectorAll("input"), function (i) { if (i.value.trim()) g.checklist[i.dataset.key] = i.value.trim(); });
    return g;
  }

  byId("g-add-session").addEventListener("click", function () { readForm(); editing.sessions.push({ id: "", date: "", start: "08:00", end: "12:00" }); drawLines("g-sessions", editing.sessions, sessionLine); });
  byId("g-add-topic").addEventListener("click", function () { readForm(); editing.topics.push({ title: "", resourcePerson: "", minutes: 0 }); drawLines("g-topics", editing.topics, topicLine); });
  byId("g-add-person").addEventListener("click", function () { readForm(); editing.resourcePersons.push({ name: "", licence: "", profession: "", foreign: false, resumeRef: "" }); drawLines("g-people", editing.resourcePersons, personLine); });
  byId("g-add-acc").addEventListener("click", function () { readForm(); editing.accreditations.push({ profession: "", proposedUnits: "", status: "draft", number: "", approvedUnits: "", approvedOn: "", approvedDates: [] }); drawLines("g-accs", editing.accreditations, accLine); });
  byId("g-new").addEventListener("click", function () { curId = ""; byId("program-pick").value = ""; loadProgram(); flash(""); });

  byId("program-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var g = readForm();
    saveConfirming("PUT", "api/program", { program: g, confirmStale: false }).then(function (saved) {
      curId = saved.id; flash("Program saved.", "ok"); return load();
    }).catch(fail);
  });

  function needProgram(box) {
    if (V) return false;
    box.appendChild(el("p", "empty", "No program is chosen. Pick one at the top of the page, or fill in and save a new one under Program."));
    return true;
  }

  /* ---------- application pack ---------- */
  function packDoc(pk) {
    var g = V.program, d = el("div", "doc");
    add(d, el("p", "stamp", "DRAFT · this tool's own working layout of Annex C (form CPDD-02) · file through CPDAS"),
      el("h3", null, "Application for accreditation of CPD program · CPD Council of/for " + pk.professionName));
    var dl = el("dl", "kv");
    [["Name of provider", S.provider.name], ["Provider accreditation no.", pk.providerAccNo || "— none recorded —"],
     ["Expiration date", pk.providerExpires || "—"], ["Name of CPD focal person", S.provider.focalPerson],
     ["Contact no.", S.provider.contact], ["E-mail address", S.provider.email],
     ["Nature of CPD program", (g.nature || "—") + " · " + (g.mode || "—")],
     [g.mode === "online" ? "Link" : "Venue and address", g.mode === "online" ? g.onlineLink : [g.venue, g.address].filter(Boolean).join(", ")],
     ["Program title", g.title], ["Date/s to be offered", (pk.dates || []).join(", ") || "—"],
     ["Program description", g.description || "—"], ["Number of target participants", g.targetParticipants || "—"],
     ["Registration fee", g.feeCentavos && g.feeCentavos !== "0.00" ? "PHP " + g.feeCentavos : "—"]
    ].forEach(function (r) { add(dl, el("dt", null, r[0]), el("dd", null, r[1] || "—")); });
    d.appendChild(dl);
    d.appendChild(el("strong", null, "Learning outcomes"));
    d.appendChild(g.learningOutcomes.length ? list(g.learningOutcomes) : el("p", "empty", "None entered."));
    d.appendChild(el("strong", null, "Program of activities"));
    d.appendChild(g.topics.length ? list(g.topics.map(function (t) { return t.title + " · " + hm(t.minutes) + " · " + (t.resourcePerson || "no resource person"); })) : el("p", "empty", "None entered."));
    d.appendChild(el("strong", null, "Resource persons"));
    d.appendChild(g.resourcePersons.length ? list(g.resourcePersons.map(function (p) {
      return p.name + (p.licence ? " · PRC " + (p.profession || "") + " " + p.licence : " · not a registered professional") + (p.foreign ? " · foreign national" : "");
    })) : el("p", "empty", "None entered."));
    var m = el("dl", "kv");
    add(m, el("dt", null, "Contact time in the topics"), el("dd", null, hm(pk.topicMinutes)),
      el("dt", null, "Scheduled time across the days"), el("dd", null, hm(pk.scheduledMinutes)),
      el("dt", null, "Units you propose"), el("dd", null, pk.proposedUnits || "— not entered —"),
      el("dt", null, "Status"), el("dd", null, pk.status));
    add(d, el("strong", null, "Hours beside the units"), m,
      el("p", "hint", "The CPD Council sets the units. This tool ships no hours-to-units table, because none could be confirmed for 2025–2026; it shows your hours next to your proposal and never turns one into the other."));
    d.appendChild(el("strong", null, "Checklist of requirements"));
    d.appendChild(list(pk.checklist.filter(function (c) { return c.applies; }).map(function (c) { return (c.ref ? "[ready] " : "[ ] ") + c.text + (c.ref ? " — " + c.ref : ""); })));
    var fb = el("dl", "kv");
    add(fb, el("dt", null, "File in CPDAS by"), el("dd", null, pk.fileBy ? pk.fileBy + (pk.daysToFile >= 0 ? " (" + pk.daysToFile + " days from today)" : " (passed " + (-pk.daysToFile) + " days ago)") : "— add the dates first —"),
      el("dt", null, "Rule"), el("dd", null, pk.leadRule.value + " " + pk.leadRule.unit + " before the first date · " + pk.leadRule.source + (pk.leadRule.confirmed ? " · confirmed by you" : " · not yet confirmed by you")),
      el("dt", null, "Holidays counted"), el("dd", null, String(pk.holidaysEntered)));
    d.appendChild(fb);
    if (pk.missing.length) { d.appendChild(el("strong", null, "Missing before you can file (" + pk.missing.length + ")")); d.appendChild(list(pk.missing, "bad")); }
    else d.appendChild(el("p", null, "Nothing this tool checks is missing. That is not PRC's evaluation: the CPD Council may still ask for more."));
    if (pk.warnings.length) { d.appendChild(el("strong", null, "Warnings")); d.appendChild(list(pk.warnings, "warn")); }
    return d;
  }
  function drawPack() {
    var box = byId("pack-body"); clear(box);
    if (needProgram(box)) return;
    if (!V.packs.length) { box.appendChild(el("p", "empty", "Add at least one profession to the program to build its application.")); return; }
    V.packs.forEach(function (pk) { box.appendChild(packDoc(pk)); });
  }
  byId("pack-print").addEventListener("click", function () { if (V) printDocs(V.packs.map(packDoc)); });

  /* ---------- participants and attendance ---------- */
  function drawPeople() {
    var profs = V ? V.program.accreditations.map(function (a) { return [a.profession, a.profession]; }) : [];
    fillSelect(byId("p-prof"), [["", "— choose —"]].concat(profs), byId("p-prof").value);
    var ss = byId("a-session"), keep = ss.value; clear(ss);
    (V ? V.program.sessions : []).forEach(function (s) { var o = el("option", null, s.date + " · " + s.start + "–" + s.end); o.value = s.id; ss.appendChild(o); });
    if (keep) ss.value = keep;
    drawAttendanceRows();
    var box = byId("people-list"); clear(box);
    if (needProgram(box)) return;
    if (!V.participants.length) { box.appendChild(el("p", "empty", "Nobody is registered yet.")); return; }
    var twins = {};
    V.lookAlikes.forEach(function (pair) { twins[pair[0]] = pair[1]; twins[pair[1]] = pair[0]; });
    V.participants.forEach(function (row) {
      var p = row.participant, v = row.verdict;
      var r = el("div", "rec " + (v.canIssue ? "ok" : (v.liveCertificate ? "" : "warn")));
      add(r, add(el("div", "head"), el("span", "name", v.name), el("span", "mono", p.profession + " " + p.licence),
        v.liveCertificate ? chip("certificate " + v.liveCertificate, "green") : (v.canIssue ? chip("can be issued", "green") : chip("not yet", "amber"))));
      var dl = el("dl"); r.appendChild(dl);
      kv(dl, "Attended", hm(v.attendedMinutes) + " of " + hm(v.scheduledMinutes));
      kv(dl, "Rule", v.requiredPercent + "%" + (v.ruleConfirmed ? "" : " (unconfirmed)"));
      kv(dl, "Units if issued", v.unitsText || "— none approved —");
      kv(dl, "Accreditation no.", v.accreditationNo || "—");
      var reasons = v.reasons.filter(function (x) { return x.indexOf("already issued") < 0; });
      if (reasons.length) r.appendChild(list(reasons, "bad"));
      if (twins[p.id]) {
        var other = V.participants.filter(function (x) { return x.participant.id === twins[p.id]; })[0];
        r.appendChild(list(["Same name as " + other.verdict.name + " (" + other.participant.licence + ") with a different licence number. Check this is not one person typed twice."], "warn"));
      }
      r.appendChild(add(el("div", "btnrow"), button("Correct this registration", "small", function () { startEdit(p); })));
      box.appendChild(r);
    });
  }
  function startEdit(p) {
    editPerson = p.id;
    byId("p-first").value = p.first; byId("p-middle").value = p.middle; byId("p-last").value = p.last;
    byId("p-prof").value = p.profession; byId("p-lic").value = p.licence;
    byId("p-save").textContent = "Save the correction"; byId("p-cancel").hidden = false;
    byId("p-first").focus();
  }
  function endEdit() { editPerson = ""; byId("person-form").reset(); byId("p-save").textContent = "Register"; byId("p-cancel").hidden = true; }
  byId("p-cancel").addEventListener("click", endEdit);
  byId("person-form").addEventListener("submit", function (e) {
    e.preventDefault();
    if (!V) { flash("Save a program first.", "bad"); return; }
    var body = { participant: { id: editPerson, programId: curId, first: byId("p-first").value, middle: byId("p-middle").value,
      last: byId("p-last").value, profession: byId("p-prof").value, licence: byId("p-lic").value }, confirmStale: false };
    saveConfirming("POST", "api/participant", body).then(function (p) {
      flash((editPerson ? "Corrected " : "Registered ") + [p.first, p.last].join(" ") + ".", "ok"); endEdit(); return load();
    }).catch(fail);
  });

  function drawAttendanceRows() {
    var box = byId("a-rows"); clear(box);
    var sid = byId("a-session").value;
    byId("a-csv").href = V && sid ? "api/attendance.csv?program=" + encodeURIComponent(curId) + "&session=" + encodeURIComponent(sid) : "#";
    byId("a-history").textContent = V ? V.history + " attendance entries recorded for this program, corrections included. Only the latest for each person and day counts." : "";
    if (!V || !sid) { box.appendChild(el("p", "empty", "Add the days under Program, and register participants, to take attendance.")); return; }
    var eff = {};
    V.attendance.forEach(function (a) { if (a.sessionId === sid) eff[a.participantId] = a; });
    V.participants.forEach(function (row) {
      var p = row.participant, cur = eff[p.id];
      var line = el("div", "arow"); line.dataset.pid = p.id;
      var who = el("div", "who", row.verdict.name); who.appendChild(el("span", "mono", p.profession + " " + p.licence + (cur ? " · recorded " + cur.recordedAt.slice(0, 16).replace("T", " ") + (cur.supersedes ? " (a correction)" : "") : " · nothing recorded")));
      var tin = input("time", cur && !cur.absent ? cur.in : ""); tin.dataset.k = "in"; tin.setAttribute("aria-label", "Time in, " + row.verdict.name);
      var tout = input("time", cur && !cur.absent ? cur.out : ""); tout.dataset.k = "out"; tout.setAttribute("aria-label", "Time out, " + row.verdict.name);
      var ab = input("checkbox"); ab.checked = !!(cur && cur.absent); ab.dataset.k = "absent"; ab.id = "ab-" + p.id;
      var abl = el("label", "check"); abl.htmlFor = ab.id; add(abl, ab, document.createTextNode("Absent"));
      var wi = el("div"); add(wi, el("span", "mini", "In"), tin);
      var wo = el("div"); add(wo, el("span", "mini", "Out"), tout);
      add(line, who, wi, wo, abl);
      box.appendChild(line);
    });
    if (!V.participants.length) box.appendChild(el("p", "empty", "Nobody is registered yet."));
  }
  byId("a-session").addEventListener("change", drawAttendanceRows);
  byId("a-save").addEventListener("click", function () {
    var sid = byId("a-session").value;
    if (!V || !sid) return;
    var rows = [];
    Array.prototype.forEach.call(byId("a-rows").querySelectorAll(".arow"), function (line) {
      var g = function (k) { return line.querySelector("[data-k=" + k + "]"); };
      var r = { participantId: line.dataset.pid, in: g("in").value, out: g("out").value, absent: g("absent").checked };
      if (r.absent || r.in || r.out) rows.push(r); // a row left blank records nothing, rather than a guess
    });
    saveConfirming("POST", "api/attendance", { programId: curId, sessionId: sid, rows: rows, confirmStale: false }).then(function (res) {
      flash(res.appended + " entr" + (res.appended === 1 ? "y" : "ies") + " added. Rows left blank recorded nothing.", "ok"); return load();
    }).catch(fail);
  });

  /* ---------- certificates ---------- */
  function certDoc(c) {
    var d = el("div", "doc cert");
    add(d, el("p", "stamp", c.supersedes ? "REISSUE · replaces " + c.supersedes : ""),
      el("div", null, c.providerName), el("div", "mono", "CPD Provider Accreditation No. " + (c.providerAccNo || "—")),
      el("div", "big", "Certificate of Attendance"), el("div", null, "is given to"), el("div", "big", c.name),
      el("div", null, c.professionName + " · PRC licence no. " + c.licence),
      el("div", null, "for attending the " + (c.nature || "program") + " " + c.programTitle),
      el("div", null, (c.dates || []).join(", ") + " · " + (c.venue || "")),
      el("div", "units", units(c.units) + " CPD units"),
      el("div", "mono", "CPD Program Accreditation No. " + c.accreditationNo),
      el("div", "mono", "Certificate No. " + c.number + " · issued " + c.issuedOn),
      el("p", null, "\u00a0"), el("div", null, c.signatory || "________________________"), el("div", null, c.signatoryTitle || "Signatory"),
      el("p", "fine", "Layout prepared by the provider with an Open MSME tool; it is not a PRC form. Units as approved by the CPD Council under the accreditation number above."));
    return d;
  }
  function drawCerts() {
    var box = byId("certs-body"); clear(box);
    byId("c-csv").href = V ? "api/certificates.csv?program=" + encodeURIComponent(curId) : "#";
    if (needProgram(box)) return;
    var share = S.rules.filter(function (r) { return r.key === "attendance-share"; })[0];
    if (share && !share.confirmed) box.appendChild(add(el("div", "cycle-warn"), el("strong", null, "Issuing is blocked: "), el("span", null, "the attendance rule (" + share.value + "%) is not confirmed. Set and confirm it under Rules & holidays.")));
    if (!V.certificates.length) { box.appendChild(el("p", "empty", "No certificates issued for this program yet.")); return; }
    V.certificates.slice().reverse().forEach(function (row) {
      var c = row.certificate;
      var r = el("div", "rec " + (row.status === "live" ? (row.stale && row.stale.length ? "warn" : "ok") : "bad"));
      add(r, add(el("div", "head"), el("span", "name", c.number), chip(row.status, row.status === "live" ? "green" : "red"), el("span", null, c.name)));
      var dl = el("dl"); r.appendChild(dl);
      kv(dl, "Licence", c.profession + " " + c.licence); kv(dl, "Units", units(c.units)); kv(dl, "Accreditation no.", c.accreditationNo);
      kv(dl, "Issued on", c.issuedOn); kv(dl, "Attended", hm(c.attendedMinutes) + " of " + hm(c.scheduledMinutes) + " (rule " + c.requiredPercent + "%)");
      if (c.supersedes) kv(dl, "Replaces", c.supersedes + " · " + c.reason);
      if (row.revocation) kv(dl, "Revoked", row.revocation.reason + " · " + row.revocation.recordedAt.slice(0, 10));
      if (row.stale && row.stale.length) r.appendChild(list(row.stale, "warn"));
      if (row.status === "live") {
        r.appendChild(add(el("div", "btnrow"),
          button("Print", "small", function () { printDocs([certDoc(c)]); }),
          button("Reissue with corrected details", "small", function () { act("reissue", c.number); }),
          button("Revoke", "small danger", function () { act("revoke", c.number); })));
      }
      box.appendChild(r);
    });
  }
  function act(what, number) {
    var reason = window.prompt((what === "revoke" ? "Revoke " : "Reissue ") + number + ". Why? This is kept on the register.");
    if (!reason) return;
    api("POST", "api/" + what, { number: number, reason: reason }).then(function (res) {
      flash(what === "revoke" ? number + " revoked. It stays on the register, marked revoked." : number + " replaced by " + res.number + ".", "ok"); return load();
    }).catch(fail);
  }
  byId("c-issue").addEventListener("click", function () {
    if (!V) return;
    api("POST", "api/issue", { participantIds: V.participants.map(function (r) { return r.participant.id; }) }).then(function (res) {
      var refused = res.refused.filter(function (v) { return !v.liveCertificate; });
      var msg = res.issued.length + " certificate(s) issued" + (res.issued.length ? ": " + res.issued.map(function (c) { return c.number; }).join(", ") : "") + ".";
      if (refused.length) msg += "\n" + refused.length + " not issued:\n" + refused.map(function (v) { return v.name + ": " + v.reasons.join("; "); }).join("\n");
      flash(msg, res.issued.length ? "ok" : "bad"); return load();
    }).catch(fail);
  });
  byId("c-print").addEventListener("click", function () {
    if (!V) return;
    var live = V.certificates.filter(function (r) { return r.status === "live"; }).map(function (r) { return certDoc(r.certificate); });
    if (!live.length) { flash("There is no live certificate to print.", "bad"); return; }
    printDocs(live);
  });

  /* ---------- report ---------- */
  function reportDoc() {
    var rep = V.report, d = el("div", "doc");
    add(d, el("p", "stamp", "WORKING COPY · this tool's own layout · the completion report is filed in CPDAS"), el("h3", null, "Post-activity report · " + V.program.title));
    var c = el("div", "counts");
    [["registered", rep.registered], ["attended", rep.attended], ["met the rule", rep.qualified], ["certificates live", rep.issued]].forEach(function (x) {
      add(c, add(el("div", "c"), el("div", "n", x[1]), el("div", "l", x[0])));
    });
    d.appendChild(c);
    var dl = el("dl", "kv");
    add(dl, el("dt", null, "Program schedule"), el("dd", null, V.program.sessions.map(function (s) { return s.date + " " + s.start + "–" + s.end; }).join(" · ") || "—"),
      el("dt", null, "Actual total number of participants"), el("dd", null, String(rep.attended)),
      el("dt", null, "Executive summary"), el("dd", null, V.program.executiveSummary || "— not written —"),
      el("dt", null, "Proceedings"), el("dd", null, V.program.proceedings || "— not written —"));
    d.appendChild(dl);
    d.appendChild(el("strong", null, "By profession"));
    d.appendChild(list(rep.byProfession.map(function (l) { return l.profession + " · accreditation " + (l.accreditation || "—") + " · " + (l.units ? l.units + " units" : "not approved") + " · registered " + l.registered + ", attended " + l.attended + ", certificates " + l.issued; })));
    if (rep.notIssued.length) { d.appendChild(el("strong", null, "Attended but no certificate (" + rep.notIssued.length + ")")); d.appendChild(list(rep.notIssued.map(function (v) { return v.name + ": " + v.reasons.join("; "); }), "bad")); }
    if (rep.noAttendance.length) { d.appendChild(el("strong", null, "Registered, no attendance recorded (" + rep.noAttendance.length + ")")); d.appendChild(list(rep.noAttendance)); }
    return d;
  }
  function drawReport() {
    var dl = byId("report-deadlines"), box = byId("report-body"); clear(dl); clear(box);
    byId("r-summary").value = V ? V.program.executiveSummary : ""; byId("r-proc").value = V ? V.program.proceedings : "";
    if (needProgram(box)) return;
    var rep = V.report;
    if (!rep.deadlines.length) dl.appendChild(el("p", "empty", "Add the program's days to see its post-activity deadlines."));
    rep.deadlines.forEach(function (d) {
      var r = el("div", "rec " + (d.passed ? "bad" : "ok"));
      add(r, add(el("div", "head"), el("span", "name", d.rule.label), chip(d.passed ? "date passed " + d.due : "by " + d.due, d.passed ? "red" : "green")),
        el("p", "hint", d.rule.value + " " + d.rule.unit + " after " + rep.dates[rep.dates.length - 1] + " · " + d.rule.source + (d.rule.confirmed ? " · confirmed by you" : " · not yet confirmed by you: check current rules")));
      dl.appendChild(r);
    });
    if (rep.deadlines.length && !rep.holidaysEntered) dl.appendChild(add(el("div", "cycle-warn"), el("span", null, "No holidays are entered, so working-day deadlines count weekends only. Enter the proclaimed holidays under Rules & holidays.")));
    box.appendChild(reportDoc());
  }
  byId("r-save").addEventListener("click", function () {
    if (!V) return;
    var g = JSON.parse(JSON.stringify(V.program));
    g.executiveSummary = byId("r-summary").value; g.proceedings = byId("r-proc").value;
    saveConfirming("PUT", "api/program", { program: g, confirmStale: false }).then(function () { flash("Report text saved.", "ok"); return load(); }).catch(fail);
  });
  byId("r-print").addEventListener("click", function () { if (V) printDocs([reportDoc()]); });

  /* ---------- provider ---------- */
  var provAccs = [];
  function drawProvider() {
    var p = S.provider;
    byId("v-name").value = p.name; byId("v-focal").value = p.focalPerson; byId("v-contact").value = p.contact;
    byId("v-email").value = p.email; byId("v-address").value = p.address; byId("v-prefix").value = p.certPrefix;
    byId("v-sign").value = p.signatory; byId("v-signtitle").value = p.signatoryTitle;
    provAccs = JSON.parse(JSON.stringify(p.accreditations));
    drawLines("v-accs", provAccs, provAccLine);
  }
  function provAccLine(a, i, items) {
    var line = el("div", "line");
    var pr = select(profOptions("— choose —"), a.profession); pr.dataset.k = "profession";
    var n = input("text", a.number); n.dataset.k = "number";
    var x = input("date", a.expires); x.dataset.k = "expires";
    return add(line, field("CPD Council", pr), field("Accreditation no.", n), field("Expires", x),
      add(el("div", "acts"), button("Remove", "small danger", function () { readLines("v-accs", provAccs); provAccs.splice(i, 1); drawLines("v-accs", provAccs, provAccLine); })));
  }
  byId("v-add-acc").addEventListener("click", function () { readLines("v-accs", provAccs); provAccs.push({ profession: "", number: "", expires: "" }); drawLines("v-accs", provAccs, provAccLine); });
  byId("prov-form").addEventListener("submit", function (e) {
    e.preventDefault();
    readLines("v-accs", provAccs);
    api("PUT", "api/provider", { name: byId("v-name").value, focalPerson: byId("v-focal").value, contact: byId("v-contact").value,
      email: byId("v-email").value, address: byId("v-address").value, certPrefix: byId("v-prefix").value,
      signatory: byId("v-sign").value, signatoryTitle: byId("v-signtitle").value, accreditations: provAccs
    }).then(function () { flash("Provider saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- rules ---------- */
  function drawRules() {
    var box = byId("rules-body"); clear(box);
    S.rules.forEach(function (r) {
      var rec = el("div", "rec " + (r.confirmed ? "ok" : "warn")); rec.dataset.key = r.key;
      add(rec, add(el("div", "head"), el("span", "name", r.label), chip(r.sourced ? "sourced" : "no published source", r.sourced ? "green" : "red"), chip(r.confirmed ? "confirmed by you" : "not confirmed", r.confirmed ? "green" : "amber")));
      var line = el("div", "line");
      var v = input("number", r.value, { min: "1", step: "1" }); v.dataset.k = "value";
      var c = input("checkbox"); c.checked = r.confirmed; c.dataset.k = "confirmed"; c.id = "rc-" + r.key;
      var cl = el("label", "check"); cl.htmlFor = c.id; add(cl, c, document.createTextNode("I have checked this figure is current"));
      add(line, field("Value, " + r.unit, v), add(el("div", "acts"), cl));
      add(rec, line, el("p", "hint", r.source + (r.sourceUrl ? " · " + r.sourceUrl : "")));
      box.appendChild(rec);
    });
    byId("h-list").value = S.holidays.join("\n");
  }
  byId("rules-save").addEventListener("click", function () {
    var rules = Array.prototype.map.call(byId("rules-body").querySelectorAll(".rec"), function (rec) {
      return { key: rec.dataset.key, value: parseInt(rec.querySelector("[data-k=value]").value, 10) || 0, confirmed: rec.querySelector("[data-k=confirmed]").checked };
    });
    var hol = byId("h-list").value.split("\n").map(function (s) { return s.trim(); }).filter(Boolean);
    api("PUT", "api/rules", { rules: rules, holidays: hol }).then(function () { flash("Rules and holidays saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- print ---------- */
  function printDocs(docs) {
    var area = byId("print-area"); clear(area);
    docs.forEach(function (d) { area.appendChild(d); });
    document.body.classList.add("printing");
    window.print();
  }
  window.addEventListener("afterprint", function () { document.body.classList.remove("printing"); clear(byId("print-area")); });

  load();
})();
