# Open Doors

**Shows which doors of your NAS are open, and who can come in.**

Every service on a NAS opens a door: a port with a number. Most doors should be open to your home only, a few
to the NAS itself, hardly any to the internet. Over the years apps come and go, a router opens ports by itself,
and nobody remembers which ones are still open. Open Doors shows all of them as what they are, and says which
ones should be closed.

![The page of Open Doors](docs/page.png)

## Features

- **Three places instead of a table.** *The street* (the whole internet), *the courtyard* (your home network)
  and *inside the house* (only the NAS itself). Each door has its number and a look of its own: the control
  panel, shared folders, databases, media, VPN, containers.
- **One sentence at the top:** "1 door should be closed", or "No door leads to the internet".
- **Asks the router** which ports it forwards to the NAS and to other devices (UPnP), and whether your provider
  gives you a public address at all.
- **Notices strangers.** When somebody from the internet really stands at a door, the app has proof that it is
  open, even if the router says nothing. IPv6 included.
- **Test from outside.** Scan a code with your phone, Wi-Fi off. The page tells within seconds whether the
  phone came in.
- **Asks each door who is there:** web page and title, encryption, end of the certificate, SSH, FTP.
- **A diary** of doors that were opened and closed. New ones are marked for a week.
- Tells the owner of a door: the TOS app, the container or the system.
- **Only looks.** It changes nothing, neither on the NAS nor in the router.
- Opens inside the TOS desktop and uses the TOS sign-in.
- English, 简体中文, Deutsch, Русский. Light and dark. Works on a phone screen.

## Installation

1. You need TOS 7.0 or later, on x86_64 or ARM64.
2. Install Open Doors from the TOS App Center and open it. The first picture is there at once; what each door
   answers follows after a minute.

**See an example** shows a NAS with one door too many.

## Permissions

| Permission | Why |
|---|---|
| Network: connections to the NAS itself | knocks once a week at each open TCP port and reads the greeting |
| Network: your router | asks for the list of port forwards every 30 minutes (UPnP). Only the default gateway is asked, never another device |
| Network: 1.1.1.1 | asks for the public address of your home by DNS, and **only** when you press "Test from outside" |
| File system: `/usr/local/open-doors/data`, `/logs`, `/var/api` | its own folders and the TOS socket folder. Everything else is read-only for the service |
| Reading `/proc/net`, `/proc/*/cmdline`, `/usr/local` | open ports and connections, Docker's port helpers, and which system user belongs to which app |
| User: `open-doors` | separate system user without any rights of its own |
| Shared folder: none | the app never looks at your files |

## Ports

None. The page is reached through TOS only.

## Files created while running

| Path (below `/usr/local/open-doors/data/`) | Purpose | Format | Created when | Growth | Lifecycle |
|---|---|---|---|---|---|
| `book.json` | known doors, diary, strangers of the last 30 days (at most 20 addresses per door), language | JSON | when something has changed, at most every ten minutes and only while the hard disks are awake | usually under 100 KB; the diary keeps 300 lines | stays through updates and removal |
| `book.unreadable.json` | damaged copy of the above | JSON | only if the file could not be read | one file | can be deleted |
| `*.tmp` | half-written copy | JSON | during a save | one at a time | renamed at once |
| `/var/api/open-doors.sock` | socket for the TOS proxy | Unix socket | at the start | none | removed before each start |

Messages go to the systemd journal. `logs/` stays empty. Purging the package removes all of this.

## What the app cannot know

- Port forwards that were made by hand in the router appear only if the router lists them. Many do not. For
  these there are the test from outside and the strangers.
- Visitors of containers pass the NAS unseen, because Docker leads them past the list of connections.
- What is behind a door is certain only for TOS apps and for services that introduce themselves. For all
  others the app says what usually has this number, and adds "judging by the number".

The rules are explained in [docs/how-it-decides.md](docs/how-it-decides.md).

## Building and testing

`./build.sh` makes both packages. `cd src && go test ./...` and `node --test tests/*.test.js` run the tests.
`tests/e2e.py` installs the package on Ubuntu 22.04 behind a simulated router, opens and closes doors and sends
a stranger; [docs/testing.md](docs/testing.md) shows the result.

## How it was made

The program, its texts and its tests were written with an AI assistant (Claude). [docs/testing.md](docs/testing.md)
says what was tested and what was not: so far on a stand-in for TOS, not on a real NAS. Reports from real devices
are very welcome.

## Support

Please open an issue: https://github.com/tiserhiistar-afk/open-doors/issues

## 中文简介

Open Doors 把 NAS 上打开的端口画成一扇扇门：“临街”的门整个互联网都能到达，“院内”的门只供家庭网络使用，
“屋内”的门只有 NAS 自己的程序使用。应用用一句话告诉您哪些门应该关上，读取路由器的端口转发列表（UPnP），
发现真正来自互联网的陌生访客，并可让您用手机扫码、从外部测试某扇门是否打开。它还记录哪些门新打开或已关闭。
应用在 TOS 桌面内打开，使用 TOS 登录；它只观察，不会更改 NAS 或路由器上的任何设置，也不访问共享文件夹。

## Changelog

### 1.0.0

- First release.

## License

MIT, see [LICENSE](LICENSE). The typeface Bitter is under the SIL Open Font License; see
[THIRD-PARTY.md](THIRD-PARTY.md).
