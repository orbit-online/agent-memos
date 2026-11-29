"use strict";

// The token comes in the address's fragment once; the page keeps it for
// the tab's life and drops it from the address bar.
const token = (() => {
  const m = location.hash.match(/token=([0-9a-f]+)/);
  try {
    if (m) sessionStorage.setItem("memo-token", m[1]);
    return m ? m[1] : sessionStorage.getItem("memo-token") || "";
  } catch { return m ? m[1] : ""; }
})();
if (location.hash) history.replaceState(null, "", location.pathname + location.search);

const $ = (id) => document.getElementById(id);
const COLORS = ["#7f77dd", "#1d9e75", "#d85a30", "#378add", "#d4537e", "#639922", "#ba7517", "#888780"];

// h builds an element; strings become text nodes, never markup.
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k === "style") el.style.cssText = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) el.append(kid instanceof Node ? kid : String(kid));
  return el;
}

// fill replaces el's children, skipping the null and false ones.
function fill(el, ...kids) { el.replaceChildren(...kids.flat().filter((k) => k != null && k !== false)); }

async function api(path, body) {
  const opts = { headers: { "X-Memo-Token": token } };
  if (body) {
    opts.method = "POST";
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const r = await fetch(path, opts);
  const data = await r.json().catch(() => ({ error: r.statusText }));
  if (!r.ok) throw Object.assign(new Error(data.error || r.statusText), { status: r.status });
  return data;
}

const S = {
  state: null, answer: null, view: "answer", open: null, editing: false, dirty: false,
  hashes: {}, color: {}, inAnswer: new Set(),
};
const key = (store, slug) => store + "\u0000" + slug;
const q = () => "transport=" + $("transport").value;

function storeLabel(source) {
  const st = S.state.stores.find((s) => s.source === source);
  return st ? st.name || source : source;
}
function memoOf(store, slug) {
  const st = S.state.stores.find((s) => s.source === store);
  return st && st.memos.find((m) => m.slug === slug);
}

// ---- notification ----

function tokens() { return $("n").value.trim().split(/\s+/).filter(Boolean); }
// naming is the set of memos whose filters name every NAME=VALUE of the
// notification, as the sidebar counts them, or null for no notification.
function naming() {
  const sel = tokens().map((t) => t.split(/=(.*)/s)).filter((p) => p.length > 1 && p[0]);
  if (!sel.length) return null;
  const set = new Set();
  for (const st of S.state.stores) {
    for (const m of st.memos) {
      if (sel.every(([n, v]) => m.filters.some((f) => f.some((c) => c.name === n && (c.values || []).includes(v))))) set.add(key(st.source, m.slug));
    }
  }
  return set;
}
function toggleAttr(name, value) {
  const t = name + "=" + value;
  const ts = tokens();
  $("n").value = (ts.includes(t) ? ts.filter((x) => x !== t) : [...ts, t]).join(" ");
  notificationChanged();
}
let timer;
function notificationChanged() {
  clearTimeout(timer);
  timer = setTimeout(async () => {
    const url = new URL(location.href);
    url.searchParams.set("n", $("n").value);
    history.replaceState(null, "", url);
    await loadAnswer();
  }, 200);
}

async function loadState() {
  S.state = await api("/api/state?" + q());
  S.state.stores.forEach((s, i) => { S.color[s.source] = COLORS[i % COLORS.length]; });
  S.hashes = await api("/api/hashes");
  renderSidebar();
  renderStoreSelects();
  renderProblemsBadge();
  await loadAnswer();
}

async function loadAnswer() {
  S.answer = await api("/api/get?" + q() + "&n=" + encodeURIComponent($("n").value));
  S.inAnswer = new Set(S.answer.blocks.map((b) => key(b.store, b.slug)));
  const bytes = S.answer.blocks.reduce((n, b) => n + new TextEncoder().encode(b.text).length, 0);
  $("size").textContent = S.answer.blocks.length + (S.answer.blocks.length === 1 ? " memo · " : " memos · ") + fmtBytes(bytes) + " · ~" + Math.round(bytes / 4).toLocaleString() + " tokens";
  renderSidebarSelection();
  render();
  if (S.open && !S.editing) openMemo(S.open.store, S.open.slug);
}

function fmtBytes(n) { return n < 1024 ? n + " B" : (n / 1024).toFixed(1) + " KB"; }

// ---- sidebar ----

function renderSidebar() {
  const box = $("names");
  box.replaceChildren();
  const filt = $("name-filter").value.toLowerCase();
  for (const n of S.state.names) {
    if (filt && !n.name.toLowerCase().includes(filt) && !n.values.some((v) => v.value.toLowerCase().includes(filt))) continue;
    const head = h("div", { class: "name" + (n.values.length > 12 && !filt ? " closed" : ""), title: n.doc || "Undocumented" },
      h("span", {}, n.name), h("span", { class: "type" }, (n.injected ? "injected " : "") + n.type));
    head.addEventListener("click", () => head.classList.toggle("closed"));
    const vals = h("div", { class: "values" });
    for (const v of [...n.values].sort((a, b) => b.uses - a.uses || a.value.localeCompare(b.value))) {
      vals.append(h("span", {
        class: "tag" + (v.doc ? "" : " undoc"), "data-attr": n.name + "=" + v.value,
        title: v.doc || "Undocumented", onclick: () => toggleAttr(n.name, v.value),
      }, v.value, h("span", { class: "n" }, v.uses)));
    }
    box.append(head, vals);
  }
  const inj = $("injected");
  inj.replaceChildren(...S.state.injected.map((x) =>
    h("div", { class: "inj" + (x.last ? "" : " shadowed"), title: "from " + storeLabel(x.store) + (x.last ? "" : ", not the last claimant") },
      h("span", { class: "k" }, x.name), h("span", { class: "o" }, "="), h("span", { class: "v" }, x.value))));
  if (!S.state.injected.length) inj.append(h("div", { class: "muted" }, "None"));
  renderSidebarSelection();
}

function renderSidebarSelection() {
  const ts = new Set(tokens());
  document.querySelectorAll(".tag[data-attr]").forEach((t) => t.classList.toggle("on", ts.has(t.dataset.attr)));
}

function renderStoreSelects() {
  const sel = $("store-filter");
  const cur = sel.value;
  sel.replaceChildren(h("option", { value: "" }, "All stores"),
    ...S.state.stores.map((s) => h("option", { value: s.source }, s.name || s.source)));
  sel.value = cur;
  const lens = $("lens");
  const keys = new Set();
  S.state.stores.forEach((s) => s.memos.forEach((m) => (m.ext || []).forEach((e) => keys.add(e.key))));
  const lcur = lens.value;
  lens.replaceChildren(h("option", { value: "" }, "No lens"), ...[...keys].sort().map((k) => h("option", { value: k }, "Group by " + k)));
  lens.value = lcur;
}

function renderProblemsBadge() {
  const b = $("problems-badge");
  const p = S.state.problems.length, w = S.state.warnings.length;
  b.hidden = !p && !w;
  b.className = "badge " + (p ? "bad" : "warn");
  b.textContent = (p ? p + " problems" : "") + (p && w ? " · " : "") + (w ? w + " warnings" : "");
}

// ---- rendering helpers ----

function constraintEl(c) {
  return h("span", {}, h("span", { class: "k" }, c.name), h("span", { class: "o" }, c.op), h("span", { class: "v" }, c.value));
}
function filtersEl(m) {
  const box = h("div", { class: "chips" });
  if (!m.filters.length) box.append(h("span", { class: "chip ext" }, "no filter"));
  m.filters.forEach((f, i) => {
    if (i) box.append(h("span", { class: "or" }, "or"));
    box.append(h("span", { class: "chip" }, ...f.flatMap((c, j) => (j ? [" ", constraintEl(c)] : [constraintEl(c)]))));
  });
  for (const b of m.before || []) box.append(h("span", { class: "chip" }, h("span", { class: "k" }, "before"), h("span", { class: "o" }, "="), h("span", { class: "r" }, b)));
  for (const a of m.after || []) box.append(h("span", { class: "chip" }, h("span", { class: "k" }, "after"), h("span", { class: "o" }, "="), h("span", { class: "r" }, a)));
  return box;
}
function problemsOf(store, slug) {
  return [
    ...S.state.problems.filter((p) => p.store === store && p.slug === slug).map((p) => ({ ...p, level: "bad" })),
    ...S.state.warnings.filter((p) => p.store === store && p.slug === slug).map((p) => ({ ...p, level: "warn" })),
  ];
}

// textEl renders instructions with their lookups as links that load the
// lookup's notification.
function textEl(text, lookups) {
  const pre = h("pre", { class: "text" });
  const bytes = new TextEncoder().encode(text);
  const dec = new TextDecoder();
  let at = 0;
  for (const l of lookups || []) {
    pre.append(dec.decode(bytes.slice(at, l.start)));
    pre.append(h("span", {
      class: "lookup", title: l.kind === "get" ? l.targets.length + " memos" : "list",
      onclick: (e) => { e.stopPropagation(); if (l.kind === "get") { $("n").value = l.arg; notificationChanged(); show("answer"); } },
    }, dec.decode(bytes.slice(l.start, l.end))));
    at = l.end;
  }
  pre.append(dec.decode(bytes.slice(at)));
  return pre;
}

// ---- views ----

function show(view) {
  S.view = view;
  document.querySelectorAll("#tabs button").forEach((b) => b.classList.toggle("on", b.dataset.view === view));
  document.querySelectorAll(".view").forEach((v) => { v.hidden = v.id !== "view-" + view; });
  render();
}

function render() {
  if (!S.state || !S.answer) return;
  ({ answer: renderAnswer, cards: renderCards, lookups: renderLookups, problems: renderProblems })[S.view]();
}

function renderAnswer() {
  const box = $("view-answer");
  box.replaceChildren();
  const head = S.answer.answer.split("\n\n")[0].split("\n").filter((l) => l && l !== "OK");
  if (head.length) box.append(h("div", { class: "report bad" }, head.join("\n")));
  if (!S.answer.blocks.length) {
    box.append(h("div", { class: "empty" }, tokens().length
      ? "No memo covers this notification."
      : "Pick values in the sidebar, or type a notification above. The answer shows what an agent gets for it."));
    return;
  }
  const per = {};
  let total = 0;
  for (const b of S.answer.blocks) {
    const n = new TextEncoder().encode(b.text).length;
    per[b.store] = (per[b.store] || 0) + n;
    total += n;
  }
  box.append(h("div", { class: "sizebar" }, ...Object.entries(per).map(([s, n]) =>
    h("span", { style: `width:${(100 * n) / total}%;background:${S.color[s]}`, title: storeLabel(s) + ": " + fmtBytes(n) }))));
  box.append(h("div", { class: "legend" }, ...Object.entries(per).map(([s, n]) =>
    h("span", {}, h("i", { style: "background:" + S.color[s] }), storeLabel(s) + " " + fmtBytes(n)))));
  let scope = null;
  for (const b of S.answer.blocks) {
    if (b.scope !== scope) {
      scope = b.scope;
      box.append(h("div", { class: "scope" }, "SCOPE: " + b.scope));
    }
    box.append(h("div", { class: "block", style: "border-left-color:" + S.color[b.store] },
      h("div", { class: "prov" },
        h("a", { onclick: () => openMemo(b.store, b.slug) }, b.slug),
        h("span", {}, storeLabel(b.store)),
        h("span", {}, fmtBytes(new TextEncoder().encode(b.text).length))),
      textEl(b.text, b.lookups)));
  }
}

function renderCards() {
  const box = $("cards");
  box.replaceChildren();
  const s = $("search").value.toLowerCase();
  const only = $("store-filter").value;
  const lens = $("lens").value;
  const named = naming();
  const hits = [];
  for (const st of S.state.stores) {
    if (only && st.source !== only) continue;
    for (const m of st.memos) {
      if (named && !named.has(key(st.source, m.slug))) continue;
      if ($("only-answer").checked && !S.inAnswer.has(key(st.source, m.slug))) continue;
      const hay = [m.slug, m.instructions, ...(m.rationale || []), ...m.filters.flat().map((c) => c.name + c.op + c.value)].join("\n").toLowerCase();
      if (s && !hay.includes(s)) continue;
      hits.push([st, m]);
    }
  }
  if (!hits.length) { box.append(h("div", { class: "empty" }, "No memo matches.")); return; }
  const groups = new Map();
  for (const [st, m] of hits) {
    const g = lens ? ((m.ext || []).find((e) => e.key === lens) || { value: "(none)" }).value : "";
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push([st, m]);
  }
  for (const [g, list] of groups) {
    if (lens) box.append(h("h3", { style: "grid-column:1/-1" }, lens + " = " + g + " (" + list.length + ")"));
    for (const [st, m] of list) box.append(cardEl(st, m));
  }
}

function cardEl(st, m) {
  const ps = problemsOf(st.source, m.slug);
  return h("div", {
    class: "card" + (m.absent ? " absent" : "") + (S.inAnswer.has(key(st.source, m.slug)) ? " in" : ""),
    style: "border-top-color:" + S.color[st.source], onclick: () => openMemo(st.source, m.slug),
  },
    h("div", { class: "head" }, h("span", { class: "slug" }, m.slug), h("span", { class: "store" }, st.name || st.source)),
    filtersEl(m),
    (m.ext || []).length ? h("div", { class: "chips" }, ...m.ext.map((e) => h("span", { class: "chip ext" }, e.key + "=" + e.value))) : null,
    ps.length ? h("div", { class: "chips" }, ...ps.map((p) => h("span", { class: "chip " + p.level, title: p.detail }, p.name))) : null,
    m.disabled ? h("span", { class: "chip ext" }, m.config_disabled ? "disabled in config" : "disabled") : null,
    h("pre", { class: "text" }, m.instructions.trim()));
}

// renderLookups draws, from each block of the answer, the memos its get
// lookups lead to, again and again: what an agent loads if it follows
// every lookup. A memo already in the answer, or seen higher up, ends a
// branch.
function renderLookups() {
  const box = $("view-lookups");
  box.replaceChildren();
  if (!S.answer.blocks.length) { box.append(h("div", { class: "empty" }, "Give a notification first.")); return; }
  const reached = new Set(S.inAnswer);
  const tree = h("div", { class: "tree" });
  const grow = (store, slug, path, depth) => {
    const m = memoOf(store, slug);
    const gets = ((m && m.lookups) || []).filter((l) => l.kind === "get");
    if (!gets.length || depth > 6) return null;
    const ul = h("ul");
    for (const l of gets) {
      const li = h("li", {}, h("span", { class: "lookup", onclick: () => { $("n").value = l.arg; notificationChanged(); show("answer"); } }, "memo:get:" + l.arg));
      if (!l.targets.length) li.append(h("span", { class: "dangling" }, "  resolves to no memo"));
      const sub = h("ul");
      for (const t of l.targets) {
        const k = key(t.store, t.slug);
        const seen = path.has(k) || S.inAnswer.has(k);
        const item = h("li", {}, h("span", { class: "node" + (seen ? " seen" : ""), onclick: () => openMemo(t.store, t.slug) }, t.slug),
          h("span", { class: "muted" }, "  " + storeLabel(t.store) + (S.inAnswer.has(k) ? " · already in the answer" : path.has(k) ? " · seen above" : "")));
        if (!seen) {
          reached.add(k);
          const deeper = grow(t.store, t.slug, new Set([...path, k]), depth + 1);
          if (deeper) item.append(deeper);
        }
        sub.append(item);
      }
      if (l.targets.length) li.append(sub);
      ul.append(li);
    }
    return ul;
  };
  const root = h("ul");
  for (const b of S.answer.blocks) {
    const sub = grow(b.store, b.slug, new Set([key(b.store, b.slug)]), 0);
    if (sub) root.append(h("li", {}, h("span", { class: "node", onclick: () => openMemo(b.store, b.slug) }, b.slug), sub));
  }
  tree.append(root);
  let bytes = 0;
  for (const k of reached) {
    const [store, slug] = k.split("\u0000");
    const m = memoOf(store, slug);
    if (m && !m.absent) bytes += new TextEncoder().encode(m.instructions.trim()).length;
  }
  box.append(h("p", { class: "muted" }, root.children.length
    ? `Following every lookup reaches ${reached.size} memos, about ${fmtBytes(bytes)} (the answer itself has ${S.inAnswer.size}).`
    : "No memo in the answer has a get lookup."));
  box.append(tree);
}

function renderProblems() {
  const box = $("view-problems");
  box.replaceChildren();
  const named = naming();
  const all = [...S.state.problems.map((p) => ({ ...p, level: "problem" })), ...S.state.warnings.map((p) => ({ ...p, level: "warning" }))]
    .filter((p) => !named || (p.slug && named.has(key(p.store, p.slug))));
  if (!all.length) {
    box.append(h("div", { class: "empty" }, named ? "No problems and no warnings in the memos that name the notification's values." : "No problems and no warnings."));
    return;
  }
  const groups = new Map();
  for (const p of all) {
    const g = p.level + ": " + p.name;
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push(p);
  }
  for (const [g, list] of groups) {
    box.append(h("details", { class: "group", open: list.length <= 10 },
      h("summary", {}, g + " (" + list.length + ")"),
      ...list.map((p) => h("div", { class: "prob" },
        p.slug ? h("a", { onclick: () => openMemo(p.store, p.slug) }, p.slug) : null,
        h("span", {}, " " + p.detail)))));
  }
}

// ---- drawer: one memo, why it is or isn't in the answer, and editing ----

async function openMemo(store, slug) {
  S.open = { store, slug };
  S.editing = false;
  const m = memoOf(store, slug);
  const d = $("drawer");
  d.hidden = false;
  if (!m) { d.replaceChildren(h("div", { class: "empty" }, "This memo is gone.")); return; }
  const st = S.state.stores.find((s) => s.source === store);
  const ex = await api(`/api/explain?${q()}&n=${encodeURIComponent($("n").value)}&store=${encodeURIComponent(store)}&slug=${encodeURIComponent(slug)}`).catch(() => null);
  fill(d,
    h("div", { class: "actions", style: "justify-content:space-between;margin-top:0" },
      h("span", { class: "muted", style: "font-size:12px" }, (st.name || store) + (m.line ? " · line " + m.line : "")),
      h("button", { onclick: closeDrawer, "aria-label": "Close" }, "Close")),
    h("h2", {}, slug),
    explainEl(m, ex),
    filtersEl(m),
    (m.ext || []).length ? h("div", { class: "chips", style: "margin-top:6px" }, ...m.ext.map((e) => h("span", { class: "chip ext" }, e.key + "=" + e.value))) : null,
    ...problemsOf(store, slug).map((p) => h("div", { class: "error", style: "margin-top:6px" }, p.name + ": " + p.detail)),
    (m.rationale || []).length ? h("div", {}, h("h3", {}, "rationale"), ...m.rationale.map((r) => h("p", { style: "margin:2px 0" }, r))) : null,
    h("h3", {}, "instructions"),
    textEl(m.instructions, m.lookups),
    st.embedded ? h("p", { class: "muted" }, "memo ships this store; it can't be edited.")
      : h("div", { class: "actions" },
        h("button", { class: "primary", onclick: () => editMemo(store, slug) }, "Edit"),
        h("button", { onclick: () => moveMemo(store, slug, -1) }, "Move up"),
        h("button", { onclick: () => moveMemo(store, slug, 1) }, "Move down"),
        h("button", { class: "danger", onclick: () => deleteMemo(store, slug) }, "Delete")),
  );
}

function explainEl(m, ex) {
  if (!tokens().length || !ex) return null;
  let verdict;
  if (ex.present) verdict = h("div", { class: "verdict ok" }, "In the answer to this notification.");
  else if (ex.absent && ex.filters.some((f) => f.covers)) verdict = h("div", { class: "verdict mid" }, "Its filter covers the notification, but the memo is absent (disabled or empty).");
  else if (!m.filters.length) verdict = h("div", { class: "verdict no" }, "No filter: it is never in an answer.");
  else verdict = h("div", { class: "verdict no" }, "Not in the answer: no filter covers the notification.");
  const box = h("div", {}, verdict);
  ex.filters.forEach((f, i) => {
    box.append(h("div", { class: "muted", style: "font-size:12px;margin-top:4px" }, "filter " + (i + 1) + (f.covers ? " covers" : " doesn't cover")));
    for (const c of f.checks) {
      box.append(h("div", { class: "check " + (c.holds ? "ok" : "no") },
        h("span", { class: "mark" }, c.holds ? "✓" : "✗"), constraintEl(c),
        h("span", { class: "muted" }, c.have.length ? "  have " + c.have.join(", ") : "  not in the notification")));
    }
  });
  return box;
}

function closeDrawer() {
  if (S.dirty && !confirm("Drop your unsaved edit?")) return;
  S.open = null; S.editing = false; S.dirty = false;
  $("drawer").hidden = true;
}

function rowsEl(items, keys) {
  const box = h("div", { class: "rows" });
  const add = (k = keys[0], v = "") => {
    const row = h("div", { class: "row" },
      h("input", { type: "text", value: k, list: "keys-" + keys[0], oninput: () => { S.dirty = true; } }),
      h("input", { type: "text", value: v, oninput: () => { S.dirty = true; } }),
      h("button", { onclick: () => { row.remove(); S.dirty = true; }, "aria-label": "Remove" }, "×"));
    box.insertBefore(row, box.lastChild);
  };
  box.append(h("datalist", { id: "keys-" + keys[0] }, ...keys.map((k) => h("option", { value: k }))));
  box.append(h("button", { onclick: () => add() }, "Add line"));
  for (const it of items || []) add(it.key, it.value);
  box.read = () => [...box.querySelectorAll(".row")].map((r) => {
    const [k, v] = r.querySelectorAll("input");
    return { key: k.value.trim(), value: v.value };
  }).filter((it) => it.key);
  return box;
}

// editMemo edits a memo, or with slug null makes a new one in store.
async function editMemo(store, slug, prefill) {
  let sh;
  try {
    sh = await api(`/api/memo?store=${encodeURIComponent(store)}&slug=${encodeURIComponent(slug || "")}`);
  } catch (e) { alert(e.message); return; }
  S.open = { store, slug: slug || "" };
  S.editing = true; S.dirty = false;
  const isNew = !slug;
  const slugIn = h("input", { type: "text", value: slug || "", placeholder: "theme-what-it-says", style: "width:100%", class: "mono", oninput: () => { S.dirty = true; } });
  const pragmas = rowsEl(isNew ? prefill || [] : sh.pragmas, ["filter", "before", "after", "state"]);
  const annotations = rowsEl(isNew ? [] : sh.annotations, ["rationale"]);
  const text = h("textarea", { rows: 14, oninput: () => { S.dirty = true; } });
  text.value = isNew ? "" : sh.instructions || "";
  const err = h("div");
  const save = async () => {
    err.replaceChildren();
    const memo = slugIn.value.trim();
    if (!memo) { err.append(h("div", { class: "error" }, "Give the memo a slug.")); return; }
    if (isNew && sh.memos && sh.memos.includes(memo)) { err.append(h("div", { class: "error" }, "The store has a memo " + memo + " already.")); return; }
    try {
      await api("/api/memo", { store, hash: sh.hash, memo, pragmas: pragmas.read(), annotations: annotations.read(), instructions: text.value });
      S.dirty = false;
      await loadState();
      openMemo(store, memo);
    } catch (e) {
      err.append(h("div", { class: "error" }, e.message + (e.status === 409 ? "\nReload the memo to see the change, then redo your edit." : "")));
    }
  };
  $("drawer").hidden = false;
  fill($("drawer"),
    h("div", { class: "actions", style: "justify-content:space-between;margin-top:0" },
      h("span", { class: "muted", style: "font-size:12px" }, (isNew ? "New memo in " : "Editing in ") + storeLabel(store)),
      h("button", { onclick: () => { if (!S.dirty || confirm("Drop your unsaved edit?")) { S.dirty = false; isNew ? closeDrawer() : openMemo(store, slug); } } }, "Cancel")),
    h("label", { class: "field" }, "slug"), slugIn,
    h("label", { class: "field" }, "pragmas"), pragmas,
    h("label", { class: "field" }, "annotations"), annotations,
    h("label", { class: "field" }, "instructions"), text,
    h("div", { class: "actions" }, h("button", { class: "primary", onclick: save }, "Save")),
    err,
    h("p", { class: "muted", style: "font-size:12px" }, "memo refuses an edit that gives the stores new problems, and one made on a file that changed since it was opened."));
  if (!isNew) slugIn.disabled = true;
}

async function moveMemo(store, slug, dir) {
  try {
    const sh = await api(`/api/memo?store=${encodeURIComponent(store)}&slug=${encodeURIComponent(slug)}`);
    const st = await api(`/api/memo?store=${encodeURIComponent(store)}`);
    const i = st.memos.indexOf(slug), j = i + dir;
    if (i < 0 || j < 0 || j >= st.memos.length) return;
    const body = { store, hash: sh.hash, memo: slug, pragmas: sh.pragmas || [], annotations: sh.annotations || [], instructions: sh.instructions || "" };
    body[dir < 0 ? "before_memo" : "after_memo"] = st.memos[j];
    await api("/api/memo", body);
    await loadState();
    openMemo(store, slug);
  } catch (e) { alert(e.message); }
}

async function deleteMemo(store, slug) {
  if (!confirm("Delete " + slug + " from " + storeLabel(store) + "?")) return;
  try {
    const sh = await api(`/api/memo?store=${encodeURIComponent(store)}`);
    await api("/api/delete", { store, hash: sh.hash, memo: slug });
    S.open = null;
    $("drawer").hidden = true;
    await loadState();
  } catch (e) { alert(e.message); }
}

function newMemo() {
  const stores = S.state.stores.filter((s) => !s.embedded);
  if (!stores.length) { alert("No store file to add a memo to: every loaded store ships with memo."); return; }
  const pick = $("store-filter").value;
  const store = stores.some((s) => s.source === pick) ? pick : stores[0].source;
  const filter = tokens().join(" ");
  editMemo(store, null, filter ? [{ key: "filter", value: filter }] : []);
}

// ---- changes on disk ----

async function poll() {
  try {
    const now = await api("/api/hashes");
    const changed = Object.keys({ ...now, ...S.hashes }).filter((k) => now[k] !== S.hashes[k]);
    if (!changed.length) return;
    if (S.dirty) {
      $("banner").hidden = false;
      $("banner").replaceChildren("A store changed on disk while you edit: " + changed.map(storeLabel).join(", ") + ". Saving will be refused; copy your text first.");
      S.hashes = now;
      return;
    }
    $("banner").hidden = true;
    await loadState();
  } catch { /* the server is gone; keep trying */ }
}

// ---- wiring ----

document.querySelectorAll("#tabs button").forEach((b) => b.addEventListener("click", () => show(b.dataset.view)));
$("n").addEventListener("input", notificationChanged);
$("transport").addEventListener("change", loadState);
$("name-filter").addEventListener("input", renderSidebar);
for (const id of ["search", "store-filter", "lens", "only-answer"]) $(id).addEventListener("input", render);
$("problems-badge").addEventListener("click", () => show("problems"));
$("new-memo").addEventListener("click", newMemo);
window.addEventListener("beforeunload", (e) => { if (S.dirty) e.preventDefault(); });
$("n").value = new URL(location.href).searchParams.get("n") || "";
loadState().catch((e) => {
  document.querySelector("main").replaceChildren(h("div", { class: "error" },
    e.status === 403 ? "This tab has no token. Open the address memo serve printed." : "Can't reach memo serve: " + e.message));
});
setInterval(poll, 2000);
