# How Open Doors decides

## Who can reach a door

Every five seconds the service reads `/proc/net/tcp`, `tcp6`, `udp` and `udp6`, the kernel's lists of open ports
and connections. Every user of the system may read them.

| Place | Condition |
|---|---|
| Inside the house | the port is bound to 127.0.0.1, ::1 or the address of a container bridge |
| The courtyard | all other ports |
| The street | the router forwards a port to it, or a stranger got a connection in the last 30 days |

A stranger is an address in the public internet that does not belong to this home. Private addresses,
100.64.0.0/10 (providers, Tailscale) and the IPv6 network of the home (/56) are no strangers.

UDP ports above 32767 are left out, because programs use them for a moment to ask others. A door counts as
opened after one minute and as closed after five, so that a restart is no news.

## What the router says

The service looks for the router with SSDP and accepts an answer only from the default gateway, and only if the
answer points to the gateway itself. Then it reads `GetExternalIPAddress` and `GetGenericPortMappingEntry`. It never
calls anything that changes the router.

If the outside address of the router is a private one, the provider shares addresses, and nobody can come in
over IPv4.

## Who is behind a door

1. The owner of the port: TOS runs each app under its own system user, and the folder of the app below
   `/usr/local` belongs to the same user. This is certain.
2. The command line of `docker-proxy` tells which container a port leads to.
3. The door itself: the service connects once, waits for a greeting, then tries TLS and a web page. Ports of
   printers are left alone, because printers print whatever they receive.
4. Otherwise the usual service of this number.

## Which doors should be closed

| Door | On the street | In the courtyard |
|---|---|---|
| Control panel, remote control, shared folders, database, control of containers | **close** | fine; database: look |
| Docker without password (2375) | **close** | **close** |
| Telnet | **close** | look |
| VPN | fine | fine |
| Anything else | look | fine |
| Opened less than a week ago | as above | look |

"This door may stay open" lowers the warning by one step. The rules are in `webui/judge.js`, their tests in
`tests/judge.test.js`.

## The test from outside

The page shows the public address of the home and the port as a QR code. For two minutes the service looks at
the list of connections three times a second. The phone counts as seen when a connection from a public address
appears at this port. The address comes from a DNS question to 1.1.1.1 (`whoami.cloudflare`), or from the router.
