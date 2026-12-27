"use strict";
// Open Doors, the page. Plain JavaScript, no libraries.

const API = "/v2/proxy/open-doors/";
const $ = (id) => document.getElementById(id);
const MIN = 60000;

let W = {}, lang = "en";
let state = null, skew = 0;   // skew: clock of the NAS minus clock of this device
let example = false, real = null, halted = false;
let shown = null;             // the door in the dialog

/* ---------- words, numbers and times ---------- */

function pickLang(wish) {
  for (const x of [wish, ...(navigator.languages || [navigator.language])].filter(Boolean)) {
    const l = x.toLowerCase();
    if (WORDS[l]) return l;
    if (l.startsWith("zh") && WORDS["zh-cn"]) return "zh-cn";
    if (WORDS[l.slice(0, 2)]) return l.slice(0, 2);
  }
  return "en";
}
function useLang(wish) {
  lang = pickLang(wish);
  W = { ...WORDS.en, ...WORDS[lang] };
  document.documentElement.lang = lang;
  for (const el of document.querySelectorAll("[data-w]")) el.textContent = t(el.dataset.w);
  $("lang").setAttribute("aria-label", t("language"));
  $("lang").replaceChildren(...Object.keys(WORDS).map((k) => new Option(WORDS[k].name, k, false, k === lang)));
}
function t(key, v = {}) {
  let s = W[key];
  if (s === undefined) return key;
  if (typeof s === "object") s = s[new Intl.PluralRules(lang).select(v.n)] ?? s.other;
  return s.replace(/\{(\w+)\}/g, (_, k) => (typeof v[k] === "number" ? num(v[k]) : v[k] ?? ""));
}
const num = (n) => new Intl.NumberFormat(lang).format(n);
const list = (a) => new Intl.ListFormat(lang).format(a);
const orList = (a) => new Intl.ListFormat(lang, { type: "disjunction" }).format(a);
const join = (l) => l.filter(Boolean).join(lang === "zh-cn" ? "" : " ");
const when = (x) => new Intl.DateTimeFormat(lang, { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" }).format(x);
const date = (x) => new Intl.DateTimeFormat(lang, { day: "numeric", month: "long", year: "numeric" }).format(x);
const now = () => (example ? state.now : Date.now() + skew);
function make(tag, text, cls) {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (cls) e.className = cls;
  return e;
}

/* ---------- talking to the NAS ---------- */

function cookie(name) {
  const p = encodeURIComponent(name) + "=";
  return document.cookie.split(";").map((x) => x.trim()).find((x) => x.startsWith(p))?.slice(p.length) || "";
}
async function ask(path, method = "GET", body) {
  const session = cookie("TMSESSNAME"), token = cookie("X-Csrf-Token");
  const r = await fetch(API + path, {
    method, credentials: "include", cache: "no-store", signal: AbortSignal.timeout(15_000),
    headers: { "Content-Type": "application/json", "X-Csrf-Token": token, "Cookie": `TMSESSNAME=${session}; X-Csrf-Token=${token};` },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (r.status === 401) { halt("signedOut"); setTimeout(toLogin, 1500); throw new Error("401"); }
  if (r.status === 403) { halt("noRight"); throw new Error("403"); }
  if (!r.ok || !(r.headers.get("Content-Type") || "").includes("json")) throw new Error("no answer");
  const v = await r.json();
  if (v.now) skew = v.now - Date.now();
  return v;
}
function toLogin() { try { window.top.location.assign("/"); } catch { window.location.assign("/"); } }
function halt(kind) {
  halted = kind !== "silent";
  if ($("door").open) $("door").close();
  $("main").hidden = true; $("blocked").hidden = false;
  $("blockedTitle").textContent = t(kind + "Title"); $("blockedText").textContent = t(kind + "Text");
  $("blockedButton").hidden = kind === "noRight";
  $("blockedButton").textContent = t(kind === "silent" ? "tryAgain" : "signIn");
  $("blockedButton").onclick = kind === "silent" ? () => tick() : toLogin;
}
let timer = 0, misses = 0, last = "";
async function tick() {
  clearTimeout(timer);
  try {
    if (!example) {
      const v = await ask("state");
      state = v; misses = 0;
      $("main").hidden = false; $("blocked").hidden = true;
      // Draw again only when something has changed, so that nothing jumps.
      const s = JSON.stringify([v.doors.map((d) => ({ ...d, last: 0 })), v.router, v.log.length, v.home, v.street, Math.floor(v.now / MIN / 10)]);
      if (s !== last) { last = s; draw(); }
      if (shown) {
        const d = v.doors.find((x) => x.key === shown.key) || shown, guests = (x) => x.visitors.map((g) => g.ip + g.in).join();
        if (guests(d) !== guests(shown)) openDoor(d); else drawTest();
      }
    }
  } catch (e) { console.warn(e.message); if (!halted && ++misses > 1) halt("silent"); }
  if (!halted) timer = setTimeout(tick, document.hidden ? MIN : testing() ? 1000 : misses ? 2000 : 10000);
}
const testing = () => !!state?.test && !state.test.visitor && now() < state.test.until && shown?.key === state.test.key;

/* ---------- the doors ---------- */

const out = (d) => state.street[d.key] || 0;
const judged = (d) => verdict(d, out(d), now(), state.began);
const nameOf = (d) => who(d).name || t("kind_" + who(d).kind);
const numbered = (d) => `${nameOf(d)} (${d.port})`;
const RANK = { red: 0, amber: 1, green: 2 };

function draw() {
  if (!state) return;
  const all = state.doors.map((d) => ({ d, v: judged(d) })).sort((a, b) => RANK[a.v.level] - RANK[b.v.level] || a.d.port - b.d.port);
  $("exampleButton").textContent = t(example ? "exampleLeave" : "exampleShow");
  $("example").hidden = !example;
  drawAnswer(all);
  fill("street", all.filter((x) => x.v.street), streetText());
  fill("yard", all.filter((x) => !x.v.street && x.d.reach === "home"), t("yardNobody"));
  fill("inside", all.filter((x) => !x.v.street && x.d.reach === "in"), t("insideNobody"));
  drawRouter(); drawLog();
  $("about").textContent = t("about", { version: state.version, date: date(state.began) });
}

function fill(id, l, nobody) {
  $(id).replaceChildren(...(l.length ? l.map(tile) : [make("p", nobody, "nobody")]));
}
function tile({ d, v }) {
  const b = make("button", undefined, "tile " + v.level), w = who(d);
  b.innerHTML = doorSvg(w.kind, d.port, v.level);
  const kind = w.name ? t("kind_" + w.kind) : t(d.box ? "ownerBoxShort" : "unknownShort");
  b.append(make("b", nameOf(d)), make("small", v.level === "green" ? kind : t("short_" + (v.level === "red" ? "red" : v.why))));
  b.setAttribute("aria-label", t("tileLabel", { name: nameOf(d), port: String(d.port) }) + (v.level === "green" ? "" : ". " + t("short_" + (v.level === "red" ? "red" : v.why))));
  b.onclick = () => openDoor(d);
  return b;
}

const streetText = () => t(state.router.answers ? (state.router.shared ? "streetShared" : "streetNobody") : "streetUnknown");

function drawAnswer(all) {
  const red = all.filter((x) => x.v.level === "red"), street = all.filter((x) => x.v.street && x.v.level === "amber"), look = all.filter((x) => !x.v.street && x.v.level === "amber");
  const names = (l) => list([...new Set(l.map((x) => numbered(x.d)))]), r = state.router;
  let head, sub = [];
  if (red.length) {
    head = t("headClose", { n: red.length });
    const far = red.filter((x) => x.v.street), near = red.filter((x) => !x.v.street);
    if (far.length) sub.push(t("subClose", { list: names(far) }));
    if (near.length) sub.push(t("subCloseHome", { list: names(near) }));
  } else if (street.length) {
    head = t("headStreet", { n: street.length });
    sub.push(t("subStreet", { list: names(street) }));
  } else {
    head = t(r.answers ? "headSafe" : "headProbably");
    sub.push(t(!r.answers ? "subUnknown" : r.shared ? "subShared" : "subSafe", { router: r.name }));
  }
  if (look.length) sub.push(t("subLook", { n: look.length }));
  $("headline").textContent = head; $("sub").textContent = join(sub);
}

function drawRouter() {
  const r = state.router, el = $("router"), others = r.maps.filter((m) => m.on && !state.home.lan.includes(m.client));
  const l = [make("p", r.answers ? t("routerAnswers", { router: r.name || t("routerNoName"), ip: state.home.gate }) : r.asked ? t("routerSilent", { ip: state.home.gate || "?" }) : t("routerSoon"))];
  if (r.outside) l.push(make("p", t(r.shared ? "routerShared" : "routerOutside", { ip: r.outside })));
  if (state.home.global.length) l.push(make("p", t("routerV6")));
  if (others.length) {
    const ul = make("ul");
    ul.append(...others.map((m) => make("li", t("routerOther", { port: String(m.out), proto: m.proto.toUpperCase(), client: m.client, name: m.name || t("noName") }))));
    l.push(make("p", t("routerOthers")), ul);
  }
  el.replaceChildren(...l);
  $("askRouter").disabled = example;
}

function drawLog() {
  const l = [...state.log].reverse().slice(0, 25);
  $("log").replaceChildren(...(l.length ? l.map((e) => {
    const li = make("li"), d = state.doors.find((x) => x.key === e.key) || { key: e.key, proto: e.key.split("/")[0], port: +e.key.split("/")[1], visitors: [] };
    li.append(make("time", when(e.t)), t("log_" + e.what, { door: numbered(d), more: e.more }));
    return li;
  }) : [make("li", t("logEmpty", { date: date(state.began) }))]));
}

/* ---------- one door ---------- */

function openDoor(d) {
  shown = d;
  const v = judged(d), w = who(d), k = d.knock || {}, guests = d.visitors.filter((x) => x.in), lastGuest = guests.reduce((a, x) => (x.last > (a?.last || 0) ? x : a), null);
  $("doorPicture").innerHTML = doorSvg(w.kind, d.port, v.level);
  $("doorPicture").className = v.street ? "" : d.reach;
  $("doorName").textContent = numbered(d);
  $("doorKind").textContent = t("kind_" + w.kind) + (w.sure ? "" : t("guess"));
  $("doorWhy").textContent = join([d.known && v.level !== "red" && v.why !== "home" && v.why !== "homeAdmin" && v.why !== "in" && v.why !== "streetVpn" ? t("youKnow") : "", t("why_" + v.why)]);
  $("doorWhy").className = v.level;
  const row = (a, b) => { const tr = make("tr"); tr.append(make("td", a), make("td", b)); return tr; };
  const speaks = k.hello ? k.hello : k.speaks === "http" ? t(k.secret ? "speaksHttps" : "speaksHttp", { title: k.title ? t("quote", { x: k.title }) : "" }).trim() : k.secret ? t("speaksSecret") : k.speaks ? t("speaksOther") : "";
  $("doorFacts").replaceChildren(...[
    row(t("fPort"), `${d.port} (${d.proto.toUpperCase()})`),
    row(t("fOwner"), d.box ? t("ownerBox", { ip: d.box, port: String(d.boxPort) }) : d.owner ? t("ownerApp", { name: d.owner }) : t("ownerSystem")),
    row(t("fSince"), d.first - state.began < 60000 ? t("sinceBegan", { date: date(d.first) }) : when(d.first)),
    speaks ? row(t("fSpeaks"), speaks) : "",
    k.until ? row(t("fCert"), t(k.until < now() ? "certOld" : "certUntil", { date: date(k.until) })) : "",
    out(d) ? row(t("fRouter"), t("routerLeads", { port: String(out(d)) })) : "",
    d.proto === "tcp" && d.reach === "home" ? row(t("fGuests"), d.box && !guests.length ? t("guestsBox") : guests.length ? t("guestsSeen", { n: guests.length, date: when(lastGuest.last), ip: lastGuest.ip }) : t("guestsNone")) : "",
  ].filter(Boolean));
  $("known").checked = d.known; $("known").disabled = example;
  $("known").closest("label").hidden = v.why === "in" || v.why === "home" || v.why === "homeAdmin" || v.why === "streetVpn";
  $("testButton").hidden = !testable(d); $("testButton").disabled = example;
  drawTest();
  if (!$("door").open) { $("door").showModal(); $("door").scrollTop = 0; }
}

function drawTest() {
  const x = state.test, mine = !!x && x.key === shown?.key;
  $("test").hidden = !mine;
  $("testButton").textContent = t(mine ? "testAgain" : "testButton");
  if (!mine) return;
  const left = Math.max(0, Math.ceil((x.until - now()) / 1000)), done = x.visitor || !left;
  $("testText").textContent = x.visitor ? "" : !x.address ? t("testNoAddress") : left ? t("testIntro") : "";
  const url = x.address ? `${shown.knock?.secret ? "https" : "http"}://${x.address.includes(":") ? `[${x.address}]` : x.address}:${x.out}/` : "";
  if (!url || done) $("testCode").replaceChildren();
  else if ($("testCode").dataset.url !== url || !$("testCode").firstChild) { $("testCode").innerHTML = QR.svg(url); $("testCode").append(make("span", url)); }
  $("testCode").dataset.url = url;
  $("testState").className = x.visitor ? "red" : "";
  $("testState").textContent = x.visitor ? t("testOpen", { ip: x.visitor }) : !x.address ? "" : left ? t("testWait", { time: `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}` }) : t("testClosed");
}

/* ---------- example ---------- */

function toggleExample() {
  if (example) { example = false; state = real; }
  else {
    real = state;
    const n = Date.now(), D = 864e5, began = n - 63 * D, home = "192.168.1.20";
    const d = (key, x = {}) => { const [proto, port] = key.split("/"); return { key, proto, port: +port, reach: "home", owner: "", box: "", boxPort: 0, first: began, last: n, open: true, known: false, knock: null, visitors: [], ...x }; };
    const page = (title, secret, days) => ({ at: n, speaks: "http", secret: !!secret, title, hello: "", until: secret ? n + days * D : 0 });
    state = {
      version: real.version, now: n, began, settings: real.settings, test: null,
      home: { gate: "192.168.1.1", lan: [home], global: ["2001:db8:4a:1::20"] },
      doors: [
        d("tcp/8181", { knock: page("TOS"), visitors: [{ ip: "203.0.113.45", first: n - 8 * D, last: n - 3e6, times: 41, in: true }, { ip: "198.51.100.23", first: n - 5 * D, last: n - 9e6, times: 12, in: true }] }), d("tcp/8443", { knock: page("TOS", true, 210) }),
        d("tcp/32400", { owner: "plex", known: false, knock: page("Plex", false) }), d("udp/51820", { owner: "wireguard" }), d("tcp/22", { knock: { at: n, speaks: "ssh", secret: true, title: "", hello: "SSH-2.0-OpenSSH_9.2p1", until: 0 } }),
        d("tcp/445"), d("tcp/2049"), d("tcp/8123", { box: "172.17.0.4", boxPort: 8123, knock: page("Home Assistant") }), d("tcp/9000", { box: "172.17.0.2", boxPort: 9000, knock: page("Portainer") }),
        d("tcp/3306", { owner: "mariadb", first: n - 2 * D, knock: { at: n, speaks: "other", secret: false, title: "", hello: "", until: 0 } }), d("tcp/18080", { first: n - 1.2 * D, knock: page("") }), d("udp/5353"),
        d("tcp/6379", { reach: "in" }), d("tcp/5050", { reach: "in" }), d("tcp/5432", { reach: "in" })],
      router: { asked: n - 6e5, answers: true, name: "Home router", outside: "192.0.2.77", shared: false, maps: [{ proto: "tcp", out: 8181, in: 8181, client: home, name: "TNAS", on: true }, { proto: "tcp", out: 32400, in: 32400, client: home, name: "Plex", on: true }, { proto: "udp", out: 51820, in: 51820, client: home, name: "WireGuard", on: true }, { proto: "udp", out: 3074, in: 3074, client: "192.168.1.50", name: "Game console", on: true }] },
      street: { "tcp/8181": 8181, "tcp/32400": 32400, "udp/51820": 51820 },
      log: [{ t: n - 21 * D, what: "street", key: "tcp/32400", more: "32400" }, { t: n - 8.1 * D, what: "street", key: "tcp/8181", more: "8181" }, { t: n - 8 * D, what: "visitor", key: "tcp/8181", more: "203.0.113.45" }, { t: n - 2 * D, what: "opened", key: "tcp/3306", more: "" }, { t: n - 1.2 * D, what: "opened", key: "tcp/18080", more: "" }],
    };
    example = true;
  }
  draw(); scrollTo(0, 0);
}

function start() {
  useLang("");
  let first = true;
  $("exampleButton").onclick = () => state && toggleExample();
  $("lang").onchange = async () => {
    const l = $("lang").value; useLang(l); draw();
    try { const v = await ask("settings", "PUT", { lang: l }); if (example) real.settings = v.settings; } catch { /* the choice still holds for this visit */ }
  };
  $("askRouter").onclick = async () => {
    $("askRouter").disabled = true; $("askRouter").textContent = t("asking");
    try { state = await ask("router", "POST"); } catch { /* the next look tells what is wrong */ }
    $("askRouter").textContent = t("askAgain"); if (!halted) draw();
  };
  $("known").onchange = async () => {
    try { state = await ask("door", "PUT", { key: shown.key, known: $("known").checked }); shown = state.doors.find((x) => x.key === shown.key) || shown; draw(); openDoor(shown); } catch { $("known").checked = shown.known; }
  };
  $("testButton").onclick = async () => {
    $("testButton").disabled = true;
    try { state = await ask("test", "POST", { key: shown.key }); drawTest(); tick(); } catch { /* as above */ }
    $("testButton").disabled = false;
  };
  $("closeDoor").onclick = () => $("door").close();
  $("door").onclose = () => { shown = null; };
  $("door").onclick = (e) => { if (e.target === $("door")) $("door").close(); };
  document.addEventListener("visibilitychange", () => { if (!document.hidden && !halted) tick(); });
  ask("state").then((v) => { state = v; if (first) { useLang(v.settings.lang); first = false; } draw(); }).catch(() => {}).finally(() => { if (!halted) tick(); });
}
start();
