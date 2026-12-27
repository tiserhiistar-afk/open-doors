# What was tested, and what was not

Tested on 26 December 2026, version 1.0.0.

## The package behind a simulated router

`tests/e2e.py` installs the package on Ubuntu 22.04 (systemd, nginx in place of TOS) behind a simulated home router
that speaks UPnP, and opens the page in Chrome. Result:

| Case | Result |
|---|---|
| Service runs, not as root, socket rights, no data without login | passed |
| Doors for the home network and inside the house are told apart, the app behind a door is named | passed |
| The router is found and lists its forwards; it was only asked, never changed | passed |
| SSH and a web page introduce themselves | passed |
| Somebody forwards the control panel to the internet | found, noted, shown as "1 door should be closed" |
| Test from outside: code shown, visitor from a public address seen | passed |
| The forward is removed: the door stays on the street, because a stranger was there | passed |
| A new door opens, a door closes, each noted once | passed |
| Restart, update, removal (only `data/` stays), purge | passed |

The full run takes a quarter of an hour. After it only the page (texts, the door window, patience with a silent NAS) and
the clean-up after a removal were changed. The released build passed the short run (`--quick`), which leaves out the
opening and closing of a new door.

## Unit tests

12 tests of the service (`go test ./...`), also with the race detector, 5 of the rules (`node --test tests/*.test.js`). The QR codes
of all six sizes were read back correctly by OpenCV.

## Not tested

- On a real TerraMaster NAS with TOS and with real routers. Router makers read the UPnP rules in different ways.
- The test from outside with a real phone over a mobile network.
- IPv6 visitors on a running system (unit tests only).
- On real ARM64 hardware.
