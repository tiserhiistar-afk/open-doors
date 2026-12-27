// node --test tests/*.test.js
const { test } = require("node:test");
const assert = require("node:assert");
const { who, verdict, testable } = require("../webui/judge.js");
const NOW = 1.8e12, BEGAN = NOW - 90 * 86400000;
const door = (key, x = {}) => { const [proto, port] = key.split("/"); return { key, proto, port: +port, reach: "home", owner: "", box: "", knock: null, visitors: [], first: BEGAN, known: false, ...x }; };
const say = (d, out = 0) => { const v = verdict(d, out, NOW, BEGAN); return v.level + " " + v.why; };
const guest = [{ ip: "203.0.113.9", last: NOW - 1000, in: true }];

test("who is behind a door", () => {
  assert.deepEqual(who(door("tcp/8181")), { name: "TOS", kind: "admin", sure: false });
  assert.deepEqual(who(door("tcp/8096", { owner: "jellyfin" })), { name: "Jellyfin", kind: "media", sure: true });
  assert.deepEqual(who(door("tcp/12345", { owner: "photo-box" })), { name: "Photo Box", kind: "web", sure: true });
  assert.equal(who(door("tcp/9222", { knock: { speaks: "ssh" } })).kind, "shell");
  assert.deepEqual(who(door("tcp/3000", { box: "172.17.0.4", knock: { speaks: "http", title: "Gitea" } })), { name: "Gitea", kind: "box", sure: true });
  assert.equal(who(door("tcp/15555")).kind, "unknown");
});

test("doors to the internet", () => {
  assert.equal(say(door("tcp/8181"), 8181), "red street_admin");
  assert.equal(say(door("tcp/445"), 445), "red street_files");
  assert.equal(say(door("tcp/22", { visitors: guest })), "red street_shell");
  assert.equal(say(door("udp/51820"), 51820), "green streetVpn");
  assert.equal(say(door("tcp/32400"), 32400), "amber street");
  assert.equal(say(door("tcp/8096", { knock: { speaks: "http", secret: false } }), 8096), "amber streetPlain");
  assert.equal(say(door("tcp/8181", { visitors: [{ last: NOW - 40 * 86400000, in: true }] })), "green homeAdmin");
  assert.equal(say(door("tcp/8181", { visitors: [{ last: NOW, in: false }] })), "green homeAdmin");
});

test("doors at home", () => {
  assert.equal(say(door("tcp/445")), "green home");
  assert.equal(say(door("tcp/2375")), "red homeDocker");
  assert.equal(say(door("tcp/3306")), "amber homeDb");
  assert.equal(say(door("tcp/3306", { reach: "in" })), "green in");
  assert.equal(say(door("tcp/23")), "amber homeTelnet");
  assert.equal(say(door("tcp/7000", { first: NOW - 86400000 })), "amber fresh");
});

test("a known door is calmer", () => {
  assert.equal(say(door("tcp/3306", { known: true })), "green homeDb");
  assert.equal(say(door("tcp/8181", { known: true }), 8181), "amber street_admin");
});

test("what a phone can test", () => {
  assert.ok(testable(door("tcp/8181")) && !testable(door("tcp/22")) && !testable(door("udp/51820")) && !testable(door("tcp/9000", { box: "172.17.0.2" })) && !testable(door("tcp/3306", { reach: "in" })));
});
