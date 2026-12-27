#!/usr/bin/env python3
"""Installs the package on Ubuntu 22.04 with systemd behind a simulated router,
opens and closes doors, forwards ports and sends a stranger from the internet.

Needs Docker, the image "tosnas" (tests/Dockerfile), the program "router"
(tests/net), Chrome and playwright.
Usage: tests/e2e.py <package.deb> <router> [--quick | --keep]
--quick leaves out the part that waits for a quarter of an hour.
"""
import json
import os
import subprocess
import sys
import time

from playwright.sync_api import Error, sync_playwright

DEB, ROUTER, ID = sys.argv[1], sys.argv[2], "open-doors"
NAS, GATE, STRANGER = "192.168.78.10", "192.168.78.1", "198.51.100.23"
MAPS = "/tmp/od-maps/list"
fails = []


def sh(*a, ok=True):
    r = subprocess.run(a, capture_output=True, text=True)
    if ok and r.returncode:
        raise SystemExit(f"{' '.join(a)}\n{r.stdout}{r.stderr}")
    return r.stdout


def box(name, cmd, ok=True):
    return sh("docker", "exec", name, "sh", "-c", cmd, ok=ok)


def ask(path, method="GET", body=None, cookie="TMSESSNAME=s; X-Csrf-Token=t", token="t"):
    data = f"-d '{json.dumps(body)}'" if body else ""
    out = box("od-nas", f"curl -s -X {method} -H 'Cookie: {cookie}' -H 'X-Csrf-Token: {token}' {data} "
              f"-w '\\n%{{http_code}}' http://127.0.0.1:8181/v2/proxy/{ID}/{path}")
    text, code = out.rsplit("\n", 1)
    return int(code), json.loads(text) if text.startswith("{") else text


def state():
    return ask("state")[1]


def door(key, s=None):
    return next((d for d in (s or state())["doors"] if d["key"] == key), None)


def wait(what, seconds):
    end = time.time() + seconds
    while time.time() < end:
        x = what()
        if x:
            return x
        time.sleep(1)
    return None


def check(what, good, seen=""):
    print(("ok    " if good else "WRONG ") + what + ("" if good else f"   {seen}"), flush=True)
    if not good:
        fails.append(what)


def maps(*lines):
    with open(MAPS, "w") as f:
        f.write("\n".join(lines) + "\n")


def clean():
    for c in ("od-nas", "od-router"):
        sh("docker", "rm", "-f", c, ok=False)
    sh("docker", "network", "rm", "odhome", ok=False)


clean()
os.makedirs(os.path.dirname(MAPS), exist_ok=True)
maps(f"51820,UDP,51820,{NAS},Tunnel", "3074,UDP,3074,192.168.78.50,Game console")
sh("sysctl", "-w", "net.bridge.bridge-nf-call-iptables=0")
sh("docker", "network", "create", "--subnet", "192.168.78.0/24", "--gateway", "192.168.78.254", "odhome")
sh("docker", "run", "-d", "--name", "od-router", "--cap-add", "NET_ADMIN", "--network", "odhome", "--ip", GATE,
   "-v", f"{os.path.abspath(ROUTER)}:/router:ro", "-v", f"{os.path.dirname(MAPS)}:/maps", "alpine:3.20",
   "sh", "-c", f"ip addr add {STRANGER}/32 dev lo; exec /router {GATE} /maps/list 192.0.2.77")
sh("docker", "run", "-d", "--name", "od-nas", "--privileged", "--cgroupns=host", "-v", "/sys/fs/cgroup:/sys/fs/cgroup:rw",
   "--tmpfs", "/run", "--tmpfs", "/tmp", "--network", "odhome", "--ip", NAS, "tosnas")
time.sleep(4)
box("od-nas", f"ip route replace default via {GATE}; cat > /root/say.py <<'E'\n"
    "import socket, sys\ns = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind((sys.argv[1], int(sys.argv[2]))); s.listen()\n"
    "while True:\n    c, _ = s.accept(); c.sendall(sys.argv[3].encode() + b'\\r\\n'); c.close()\nE")
for unit, where, port, hello in (("ssh", "0.0.0.0", 22, "SSH-2.0-OpenSSH_9.2p1"), ("sql", "127.0.0.1", 3306, "x")):
    box("od-nas", f"systemd-run --unit fake-{unit} python3 /root/say.py {where} {port} {hello} 2>&1")
sh("docker", "cp", "tests/nginx.conf", "od-nas:/etc/nginx/nginx.conf")
sh("docker", "cp", DEB, "od-nas:/root/app.deb")
# What TOS does before it installs a package.
box("od-nas", f"useradd -r -M -s /usr/sbin/nologin {ID}; ln -s /usr/local/{ID}/init.d/{ID}.service /etc/systemd/system/{ID}.service")
# An app of its own user, as TOS apps are.
box("od-nas", "useradd -r -M -s /usr/sbin/nologin photo-box; mkdir -p /usr/local/photo-box; chown photo-box /usr/local/photo-box; "
    "systemd-run --unit photo-box --uid photo-box --working-directory /usr/local/photo-box python3 -m http.server 8090 2>&1")
print(box("od-nas", "dpkg -i /root/app.deb 2>&1").strip().splitlines()[-1])
box("od-nas", "systemctl restart nginx")
time.sleep(5)
check("service runs", box("od-nas", f"systemctl is-active {ID}", ok=False).strip() == "active", box("od-nas", f"journalctl -u {ID} -n 20", ok=False))
check("does not run as root", box("od-nas", f"ps -o user:20= -p $(systemctl show -p MainPID --value {ID})").strip() == ID)
check("socket rights", box("od-nas", f"stat -c '%a %U:%G' /var/api/{ID}.sock").strip() == f"660 {ID}:{ID}")
check("no login, no data", ask("state", cookie="a=b")[0] == 401 and ask("state", token="")[0] == 401 and ask("test", "POST", {"key": "tcp/8181"}, token="x")[0] == 401)

s = state()
check("doors for the home network", all(door(k, s) and door(k, s)["reach"] == "home" for k in ("tcp/8181", "tcp/22", "tcp/8090")), [d["key"] for d in s["doors"]])
check("doors inside the house", door("tcp/3306", s) and door("tcp/3306", s)["reach"] == "in", door("tcp/3306", s))
check("the app behind a door is named", door("tcp/8090", s)["owner"] == "photo-box", door("tcp/8090", s))
s = wait(lambda: (lambda x: x if x["router"]["answers"] else None)(state()), 45)
check("the router answers", s and s["router"]["name"] == "Attic Router" and s["router"]["outside"] == "192.0.2.77" and len(s["router"]["maps"]) == 2, state()["router"])
check("the first knock comes within two minutes", wait(lambda: (door("tcp/22") or {}).get("knock"), 120) is not None)
s = state()
check("ssh is recognised", door("tcp/22", s)["knock"]["speaks"] == "ssh", door("tcp/22", s))
k = wait(lambda: (door("tcp/8181") or {}).get("knock"), 30) or {}
check("the web page is recognised", k.get("speaks") == "http" and not k.get("secret"), k)

print("-- somebody forwards the control panel to the internet")
maps(f"51820,UDP,51820,{NAS},Tunnel", "3074,UDP,3074,192.168.78.50,Game console", f"18181,TCP,8181,{NAS},Remote access")
_, s = ask("router", "POST")
check("the new forward is found", s["street"].get("tcp/8181") == 18181, s["street"])
check("and noted", s["log"] and s["log"][-1]["what"] == "street" and s["log"][-1]["key"] == "tcp/8181", s["log"])

with sync_playwright() as p:
    b = p.chromium.launch(executable_path="/usr/bin/google-chrome", args=["--no-sandbox", "--no-proxy-server"])
    c = b.new_context(viewport={"width": 1120, "height": 900}, locale="en-CA")
    c.add_cookies([{"name": n, "value": v, "domain": NAS, "path": "/"} for n, v in (("TMSESSNAME", "s"), ("X-Csrf-Token", "t"))])
    page = c.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("console", lambda m: m.type == "error" and errors.append(m.text))

    def until(what, seconds=20):
        """Asks the page itself; its security policy allows no other way."""
        for _ in range(seconds * 10):
            try:
                if page.evaluate(what):
                    return True
            except Error:
                pass  # the page is still loading
            page.wait_for_timeout(100)
        return False

    page.goto(f"http://{NAS}:8181/{ID}/")
    until("state !== null")
    check("the page says what to do", page.inner_text("#headline") == "1 door should be closed.", page.inner_text("#headline"))
    check("the door is on the street", "TOS" in page.inner_text("#street") and "Close this door" in page.inner_text("#street"), page.inner_text("#street"))
    check("the other device is listed", "Game console" in page.inner_text("#router"), page.inner_text("#router"))

    print("-- a test from outside")
    page.click("#street .tile")
    page.click("#testButton")
    check("the code is shown", until("!!document.querySelector('#testCode svg')", 30) and "http://192.0.2.77:18181/" in page.inner_text("#testCode"), page.inner_text("#test"))
    time.sleep(2)
    # The stranger opens the page as a browser does and stays for a moment.
    box("od-router", f"ip route add {NAS}/32 dev eth0 src {STRANGER} 2>/dev/null; (printf 'GET / HTTP/1.1\\r\\nHost: x\\r\\n\\r\\n'; sleep 3) | nc -s {STRANGER} {NAS} 8181 >/dev/null; ip route del {NAS}/32", ok=False)
    check("the phone is seen", until("!!state.test.visitor", 15) and STRANGER in page.inner_text("#testState"), page.inner_text("#test"))
    check("the door tells of the visitor at once", until("document.getElementById('doorFacts').innerText.includes('%s')" % STRANGER, 10), page.inner_text("#doorFacts"))
    page.screenshot(path="/tmp/od-test.png")
    page.click("#closeDoor")
    s = state()
    check("the stranger is noted", any(v["ip"] == STRANGER and v["in"] for v in door("tcp/8181", s)["visitors"]) and any(e["what"] == "visitor" for e in s["log"]), door("tcp/8181", s))

    print("-- the forward is removed, the stranger was there all the same")
    maps(f"51820,UDP,51820,{NAS},Tunnel")
    page.click("#askRouter")
    check("the door stays on the street", until("!state.street['tcp/8181']", 30) and page.evaluate("judged(state.doors.find((d) => d.key === 'tcp/8181')).street"), page.evaluate("state.street"))
    page.click("#street .tile")
    page.check("#known")
    check("a door can be marked as known", until("state.doors.find((d) => d.key === 'tcp/8181').known", 10))
    page.click("#closeDoor")
    check("no errors on the page", not errors, errors)
    b.close()

QUICK = "--quick" in sys.argv
if not QUICK:
    print("-- a new door opens, twelve minutes after the start")
    time.sleep(max(0, 640 - (state()["now"] - state()["began"]) / 1000))
    box("od-nas", "systemd-run --unit fake-new python3 /root/say.py 0.0.0.0 7000 hello 2>&1")
    check("the new door is noted", wait(lambda: any(e["what"] == "opened" and e["key"] == "tcp/7000" for e in state()["log"]), 90), state()["log"])
    box("od-nas", "systemctl stop fake-new")
    box("od-nas", f"systemctl restart {ID}")
    time.sleep(4)
    s = state()
    check("a restart keeps the book", door("tcp/8181", s)["known"] and len(door("tcp/8181", s)["visitors"]) == 1 and len(s["log"]) >= 3, s["log"])
    check("the closed door is noted after five minutes", wait(lambda: any(e["what"] == "closed" and e["key"] == "tcp/7000" for e in state()["log"]), 400), state()["log"])

print("-- update, removal")
n = len(state()["log"])
box("od-nas", "dpkg -i /root/app.deb 2>&1")
time.sleep(4)
check("an update keeps the book and runs on", box("od-nas", f"systemctl is-active {ID}", ok=False).strip() == "active" and len(state()["log"]) >= n)
box("od-nas", f"dpkg -r {ID} 2>&1")
check("removal stops the service", box("od-nas", f"systemctl is-active {ID}", ok=False).strip() != "active")
check("removal leaves only the data folder", box("od-nas", f"ls -A /usr/local/{ID}", ok=False).split() == ["data"], box("od-nas", f"ls -A /usr/local/{ID}", ok=False))
box("od-nas", f"dpkg --purge {ID} 2>&1")
check("purge leaves nothing", box("od-nas", f"ls -d /usr/local/{ID} /var/api/{ID}.sock 2>/dev/null", ok=False).strip() == "")
asked = {l.split("#")[-1].strip('"') for l in subprocess.run(["docker", "logs", "od-router"], capture_output=True, text=True).stderr.splitlines() if "#" in l}
check("the router was only asked, never changed", asked == {"GetExternalIPAddress", "GetGenericPortMappingEntry"}, asked)
if "--keep" not in sys.argv:
    clean()
print(("\nALL GOOD (short run)" if QUICK else "\nALL GOOD") if not fails else f"\n{len(fails)} WRONG: " + "; ".join(fails))
sys.exit(bool(fails))
