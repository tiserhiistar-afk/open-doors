"use strict";
// What is known about ports, and the rules that say whether a door is fine.
// No page, no network: tests/judge.test.js runs this file with node.

// What usually listens where: [name, kind]
const PORTS = {
  "tcp/21": ["FTP", "files"], "tcp/22": ["SSH", "shell"], "tcp/23": ["Telnet", "shell"], "tcp/25": ["SMTP", "mail"], "tcp/53": ["DNS", "helper"], "udp/53": ["DNS", "helper"],
  "udp/67": ["DHCP", "helper"], "udp/69": ["TFTP", "files"], "tcp/80": ["TOS", "admin"], "tcp/111": ["rpcbind", "helper"], "udp/111": ["rpcbind", "helper"], "udp/123": ["NTP", "helper"],
  "udp/137": ["NetBIOS", "files"], "udp/138": ["NetBIOS", "files"], "tcp/139": ["SMB", "files"], "tcp/143": ["IMAP", "mail"], "udp/161": ["SNMP", "helper"], "tcp/443": ["TOS", "admin"],
  "tcp/445": ["SMB", "files"], "tcp/465": ["SMTP", "mail"], "udp/500": ["IPsec", "vpn"], "tcp/515": ["LPD", "helper"], "tcp/548": ["AFP", "files"], "tcp/587": ["SMTP", "mail"], "tcp/631": ["CUPS", "helper"], "udp/631": ["CUPS", "helper"],
  "tcp/873": ["rsync", "files"], "tcp/993": ["IMAP", "mail"], "tcp/1194": ["OpenVPN", "vpn"], "udp/1194": ["OpenVPN", "vpn"], "udp/1701": ["L2TP", "vpn"], "tcp/1723": ["PPTP", "vpn"],
  "tcp/1880": ["Node-RED", "web"], "tcp/1883": ["MQTT", "helper"], "udp/1900": ["SSDP", "helper"], "tcp/2049": ["NFS", "files"], "udp/2049": ["NFS", "files"], "tcp/2283": ["Immich", "web"],
  "tcp/2375": ["Docker", "docker"], "tcp/2376": ["Docker", "docker"], "tcp/3000": ["", "web"], "tcp/3260": ["iSCSI", "files"], "tcp/3306": ["MySQL", "db"], "tcp/3389": ["RDP", "shell"], "udp/3702": ["WS-Discovery", "helper"], "tcp/5357": ["WS-Discovery", "helper"],
  "udp/4500": ["IPsec", "vpn"], "tcp/5050": ["TOS Daemon", "helper"], "tcp/5201": ["iperf3", "helper"], "udp/5353": ["mDNS", "helper"], "udp/5355": ["LLMNR", "helper"], "tcp/5355": ["LLMNR", "helper"], "tcp/5432": ["PostgreSQL", "db"], "tcp/5900": ["VNC", "shell"], "tcp/6379": ["Redis", "db"],
  "tcp/6767": ["Bazarr", "web"], "tcp/6789": ["NZBGet", "web"], "tcp/6881": ["BitTorrent", "share"], "udp/6881": ["BitTorrent", "share"], "tcp/7359": ["Jellyfin", "media"], "udp/7359": ["Jellyfin", "media"], "tcp/7878": ["Radarr", "web"],
  "tcp/8096": ["Jellyfin", "media"], "tcp/8112": ["Deluge", "web"], "tcp/8123": ["Home Assistant", "web"], "tcp/8181": ["TOS", "admin"], "tcp/8200": ["MiniDLNA", "media"], "tcp/8384": ["Syncthing", "web"], "tcp/8443": ["TOS", "admin"], "tcp/8686": ["Lidarr", "web"], "tcp/8883": ["MQTT", "helper"], "tcp/8920": ["Jellyfin", "media"], "tcp/8989": ["Sonarr", "web"],
  "tcp/9000": ["Portainer", "docker"], "tcp/9001": ["Portainer", "docker"], "tcp/9090": ["Prometheus", "web"], "tcp/9091": ["Transmission", "web"], "tcp/9100": ["Prometheus", "helper"], "tcp/9117": ["Jackett", "web"], "tcp/9200": ["Elasticsearch", "db"], "tcp/9443": ["Portainer", "docker"], "tcp/9696": ["Prowlarr", "web"],
  "tcp/11211": ["memcached", "db"], "tcp/11434": ["Ollama", "web"], "tcp/19999": ["Netdata", "web"], "tcp/22000": ["Syncthing", "share"], "udp/21027": ["Syncthing", "share"], "udp/22000": ["Syncthing", "share"], "tcp/27017": ["MongoDB", "db"], "tcp/32400": ["Plex", "media"], "udp/41641": ["Tailscale", "vpn"], "udp/51820": ["WireGuard", "vpn"], "tcp/61208": ["Glances", "web"],
};

// Doors through which a stranger could take over the NAS or read its files.
const DELICATE = ["admin", "shell", "files", "db", "docker"];

const NAMES = { mariadb: "MariaDB", postgresql: "PostgreSQL", wireguard: "WireGuard", qbittorrent: "qBittorrent", phpmyadmin: "phpMyAdmin", openvpn: "OpenVPN", minidlna: "MiniDLNA", nzbget: "NZBGet", jdownloader: "JDownloader", photoprism: "PhotoPrism", gitlab: "GitLab", mongodb: "MongoDB", owncloud: "ownCloud", libreoffice: "LibreOffice" };
const pretty = (id) => NAMES[id.toLowerCase()] || id.replace(/[-_]+/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());

// who says what is behind a door: { name, kind }. An app that runs under its
// own user is certain, everything else is what usually is there.
function who(d) {
  const p = PORTS[d.key], k = d.knock || {};
  if (d.owner) return { name: p && p[0] && d.owner.toLowerCase().startsWith(p[0].toLowerCase().slice(0, 5)) ? p[0] : pretty(d.owner), kind: p ? p[1] : k.speaks === "ssh" ? "shell" : k.speaks === "ftp" ? "files" : "web", sure: true };
  if (k.speaks === "ssh") return { name: "SSH", kind: "shell", sure: true };
  if (k.speaks === "ftp") return { name: "FTP", kind: "files", sure: true };
  if (d.box) return { name: k.title || (p && p[0]) || "", kind: p && p[0] ? p[1] : "box", sure: !!k.title };
  if (p && p[0]) return { name: p[0], kind: p[1], sure: false };
  if (k.title) return { name: k.title, kind: "web", sure: true };
  return { name: "", kind: "unknown", sure: false };
}

const DAY = 86400000;

// verdict says how a door is: red (close it), amber (have a look), green.
//   out: the port at the router that leads here, or 0
function verdict(d, out, now, began) {
  const { kind } = who(d), guests = d.visitors.filter((v) => v.in && now - v.last < 30 * DAY).length;
  const street = !!out || guests > 0;
  const say = (level, why) => ({ level: d.known && level !== "green" ? (level === "red" ? "amber" : "green") : level, why, street });
  if (d.reach === "in") return say("green", "in");
  if (street) {
    if (kind === "vpn") return say("green", "streetVpn");
    if (DELICATE.includes(kind)) return say("red", "street_" + kind);
    return say("amber", d.knock && d.knock.speaks === "http" && !d.knock.secret ? "streetPlain" : "street");
  }
  if (d.port === 2375 && d.proto === "tcp") return say("red", "homeDocker");
  if (d.port === 23 && d.proto === "tcp") return say("amber", "homeTelnet");
  if (kind === "db") return say("amber", "homeDb");
  if (d.first - began > 600000 && now - d.first < 7 * DAY) return say("amber", "fresh");
  return say("green", kind === "admin" ? "homeAdmin" : "home");
}

// These ports are blocked by browsers, so a phone cannot knock at them.
const BLOCKED = new Set([1, 7, 9, 11, 13, 15, 17, 19, 20, 21, 22, 23, 25, 37, 42, 43, 53, 69, 77, 79, 87, 95, 101, 102, 103, 104, 109, 110, 111, 113, 115, 117, 119, 123, 135, 137, 139, 143, 161, 179, 389, 427, 465, 512, 513, 514, 515, 526, 530, 531, 532, 540, 548, 554, 556, 563, 587, 601, 636, 989, 990, 993, 995, 1719, 1720, 1723, 2049, 3659, 4045, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6697, 10080]);
const testable = (d) => d.proto === "tcp" && d.reach === "home" && !d.box && !BLOCKED.has(d.port);

if (typeof module !== "undefined") module.exports = { who, verdict, testable, PORTS };
