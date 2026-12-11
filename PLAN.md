# easypxe: plan

A simple, MIT-licensed PXE boot server. One container (or one binary plus a systemd unit) brings DHCP, TFTP, HTTP boot, an SMB share for Windows Setup and a web UI. The admin uploads a Windows ISO, fills in an unattend form, and machines on the network can install Windows unattended from a boot menu. Everything is controlled from the web UI. The only settings outside the UI are a few env vars (password, ports, data dir).

## Non-goals (on purpose)

- No per-host configuration: no MAC-to-profile mapping, no host inventory, no per-machine computer names. Every machine sees the same boot menu.
- No imaging/capture (no FOG/Clonezilla style).
- No WDS/MDT/SCCM features (task sequences, app deployment, driver groups per model).
- No multi-user or roles. One admin login from the env.
- No ADK requirement. Everything comes from the admin's own Windows ISO.

## How it works (boot flow)

```
PC (PXE)                    easypxe
  | DHCPDISCOVER  ------->  proxyDHCP (or full DHCP) answers with boot file by arch:
  |                           BIOS        -> undionly.kpxe          (TFTP)
  |                           UEFI x64    -> ipxe.efi              (TFTP)
  |                           UEFI HTTP   -> http://<ip>:8080/ipxe.efi
  |                           already iPXE-> http://<ip>:8080/boot.ipxe
  | iPXE menu      <------  boot.ipxe (generated from the UI config)
  | "Windows 11 Pro (auto, wipes disk)"
  | wimboot + bootmgr, BCD, boot.sdi, boot.wim   (HTTP, straight from the extracted ISO)
  |   + injected winpeshl.ini, install.cmd       (rendered per menu entry)
  | WinPE: install.cmd
  |   wpeinit, net use \\<ip>\easypxe (read-only user)
  |   detect firmware (PEFirmwareType) -> pick UEFI/GPT or BIOS/MBR unattend
  |   optional Win11 bypass (LabConfig) -> setup.exe /unattend:...
  | Windows installs, OOBE skipped, FirstLogonCommands run
  | optional callback: POST /api/report  -> "finished" in the boot log
```

Key trick: wimboot can inject files into `X:\Windows\System32` at boot time, so the stock `boot.wim` from the ISO is used unchanged. No WIM editing, no ADK, no WinPE build step.

## Components

| Part | Choice | Why |
|---|---|---|
| Core | Go, single static binary | In-process DHCP/proxyDHCP, TFTP, HTTP; easy direct install; small image |
| DHCP | `insomniacslk/dhcp` (BSD-3) | proxyDHCP (port 67 + 4011) and full DHCP |
| TFTP | `pin/tftp` (MIT) | blocksize/windowsize options for speed |
| Web UI | Svelte + Vite, embedded in the binary (`embed`) | small bundle, no separate web server |
| Storage | SQLite via `modernc.org/sqlite` (pure Go, no cgo) | config, leases, boot log in one file |
| iPXE | upstream binaries (ipxe.efi, snponly.efi, undionly.kpxe), pinned version | no custom build; later swap to the signed set for Secure Boot |
| wimboot | upstream release, pinned | boots WinPE from HTTP |
| SMB | Samba `smbd`, supervised by easypxe, own `smb.conf` in the data dir | Windows Setup needs a share for `install.wim`; never touches the host's Samba config |
| ISO extract | `7zz` (7-Zip) | Windows ISOs are UDF; no loop mount, no privileges |
| WIM info | own Go parser of the WIM header XML | lists editions of `install.wim`/`install.esd` without wimlib |

Licences: easypxe code is MIT. iPXE and wimboot (GPLv2), Samba (GPLv3) and 7-Zip (LGPL) are shipped as separate programs (aggregation). `THIRD_PARTY.md` lists versions and source links. No Microsoft files are shipped; the admin uploads their own ISO.

## Network modes (chosen in the UI)

1. **proxyDHCP (default)**: the existing DHCP server (router, Windows Server) keeps handing out IPs. easypxe only answers PXE clients with boot info. Nothing to change on the network.
2. **Full DHCP**: for isolated lab/bench networks. Range, subnet, gateway, DNS, lease time; lease list in the UI.
3. **Off**: the admin sets options 66/67 on their own DHCP server; the UI shows the exact values to set (per architecture).

"Detect DHCP servers" button: sends a DHCPDISCOVER and lists who answers, then recommends proxy or full mode. Full mode refuses to start if another DHCP server answers on the interface (with an override checkbox).

## Web UI

Login with the env password, session cookie, login rate limit. UI on HTTPS with a self-signed cert generated on first start (own cert via env optional). Boot files stay on plain HTTP because iPXE and WinPE need it; that port serves only boot paths, no API.

Pages:

- **Dashboard**: status of DHCP/proxyDHCP, TFTP, HTTP, SMB (running, port, errors); server IP and interface; last boots; disk usage.
- **Network**: interface, mode (proxy / full / off), full-DHCP settings, DHCP detection, leases.
- **Images**: import a Windows ISO by upload (chunked, resumable, multi-GB), by URL, or by dropping it into `data/import/` (watched folder). Shows progress, edition list, size, delete.
- **Windows profiles** (unattend): form, live XML preview, optional raw XML override (expert).
- **Boot menu**: entries (image + profile, or manual setup without unattend), order, default entry, timeout, title. Built-in entries: boot from local disk, iPXE shell, reboot. Optional: chainload netboot.xyz.
- **Logs**: live log (SSE) of DHCP/TFTP/HTTP/SMB events and the boot log (MAC, arch, IP, chosen entry, time, "finished" callback).
- **Settings**: TFTP tuning, SMB on/off, export/import config (JSON, without ISOs), Secure Boot info.

UI languages: English and German from the start.

## Windows unattend profile (form fields)

- Name, description
- Edition (from the image's edition list), product key (empty, generic key, or own key)
- UI language, locale, keyboard, time zone (defaults: de-CH, Swiss German keyboard, W. Europe Standard Time)
- Disk: wipe disk 0 and partition automatically (GPT for UEFI, MBR for BIOS, both files generated, `install.cmd` picks one), or "let me choose" (manual disk step)
- Local admin: user name, password (stored encrypted in SQLite, written into the XML at render time)
- Computer name: random (`*`) or prefix plus random suffix. No per-host names.
- Skip OOBE: EULA, privacy, online account (Win11 local account), network page
- Windows 11 hardware check bypass (TPM, Secure Boot, RAM, CPU) on/off
- Auto logon once (for first-logon scripts) on/off
- FirstLogonCommands: textarea, one command per line
- "Report to easypxe when finished" on/off (PowerShell callback)

Domain join, drivers per model, app installs: not in v1. FirstLogonCommands covers simple cases.

## Linux (in v1)

Same idea as Windows: import an ISO (or pick a netboot download), easypxe detects the distro family and makes a menu entry. Optional simple unattend profile per family, same "no per-host" rule.

| Family | Detected by | Boot | Install source | Optional unattend |
|---|---|---|---|---|
| Ubuntu (server/desktop, casper) | `casper/vmlinuz` | kernel + initrd over HTTP | `url=` the ISO over HTTP (loaded into RAM) | autoinstall (cloud-init `user-data`/`meta-data` served over HTTP) |
| Debian | netboot download (`netboot.tar.gz` from deb.debian.org, by release) | kernel + initrd over HTTP | Debian mirror (internet) | preseed served over HTTP |
| RHEL family (Rocky, Alma, Fedora, RHEL) | `images/pxeboot/vmlinuz` + `.treeinfo` | kernel + initrd over HTTP | `inst.repo=` the extracted ISO over HTTP | kickstart served over HTTP |
| Anything else (live/rescue ISOs) | fallback | iPXE `sanboot` of the ISO over HTTP | the ISO itself | none |

Linux profile form (shared fields, rendered into autoinstall / preseed / kickstart): locale, keyboard, time zone, hostname (fixed or prefix + random), user + password (hashed), SSH public key, wipe disk 1 with default layout, packages to add, post-install commands, "report finished" callback. Raw override per format for experts.

Debian from the DVD/netinst ISO is not supported in v1 (its installer initrd expects a CD); Debian goes through the official netboot files, which easypxe downloads on request in the UI.

## Environment variables

| Var | Default | Meaning |
|---|---|---|
| `EASYPXE_ADMIN_PASSWORD` | required (or `_FILE`) | refuses to start without it |
| `EASYPXE_ADMIN_USER` | `admin` | |
| `EASYPXE_UI_PORT` | `8443` | HTTPS web UI |
| `EASYPXE_BOOT_PORT` | `8080` | HTTP boot files (unauthenticated, read-only) |
| `EASYPXE_DATA_DIR` | `/data` | ISOs, extracted images, SQLite, certs, smb.conf |
| `EASYPXE_INTERFACE` | auto | preselect interface; can be changed in the UI |
| `EASYPXE_SERVER_IP` | auto | override the advertised IP (multi-homed hosts) |
| `EASYPXE_TLS_CERT` / `_KEY` | self-signed | own certificate for the UI |
| `TZ` | `Europe/Zurich` | |

## Deployment

**Container** (`ghcr.io/eliasthecactus/easypxe`, amd64 + arm64):

```yaml
services:
  easypxe:
    image: ghcr.io/eliasthecactus/easypxe:latest
    network_mode: host          # required: DHCP broadcasts, TFTP, SMB
    cap_add: [NET_ADMIN, NET_RAW, NET_BIND_SERVICE]
    environment:
      EASYPXE_ADMIN_PASSWORD: change-me
    volumes:
      - ./data:/data
    restart: unless-stopped
```

Host networking is required, so it runs on a Linux host (Docker Desktop on Mac/Windows does not work for DHCP). The image is Alpine-based with `smbd` and `7zz`.

**Direct install** (Debian/Ubuntu): `curl -fsSL .../install.sh | sudo bash`
- downloads the release binary for the CPU arch, installs `samba` and `7zip` via apt
- creates `/etc/easypxe/easypxe.env` (asks for the password), `/var/lib/easypxe`, a systemd unit
- disables the distro's own `smbd` service only if the admin agrees (port 445 conflict), otherwise SMB stays off with a warning in the UI
- `install.sh --uninstall` removes everything except the data dir

Ports used: 67/udp, 4011/udp, 69/udp, 8080/tcp, 8443/tcp, 445/tcp. The dashboard shows each port's state and which process blocks it if it cannot bind.

## Security notes (stated plainly in the README)

- Boot files, `install.cmd` and the rendered unattend XML are served without login on the boot port, so anyone on the LAN can read them, including the local admin password of a profile. This is how PXE works (WDS has the same issue). Recommendation: use a temporary admin password or LAPS, and run easypxe on a deployment VLAN.
- The SMB share is read-only with a random generated user; its credentials are inside `install.cmd`.
- Full DHCP mode can break a network: guarded by detection and a confirmation dialog.

## Secure Boot (since v0.2.0, see the v0.2.0 section)

Decision: v1 requires Secure Boot to be off on the clients; the README says so and the dashboard shows it. Later (phase 5): iPXE has a Microsoft-signed shim since November 2025 (iPXE 16.1) that loads iPXE binaries signed by the iPXE CA. easypxe uses upstream iPXE binaries from the start so that switching to the signed set later is a file swap, not a rebuild. Open for phase 5: whether wimboot is covered by that chain; fallback is a WDS-style path (Microsoft's signed `bootmgfw.efi` + BCD + `boot.wim` over TFTP).

## Repo layout

```
easypxe/
  cmd/easypxe/            main
  internal/
    config/  auth/  store/          env, sessions, SQLite
    dhcp/   tftp/  httpboot/        network services
    smb/                            smbd supervisor + smb.conf
    images/                         ISO import, 7z extract, WIM XML parser
    unattend/                       profile -> autounattend.xml (UEFI + BIOS), install.cmd
    menu/                           boot.ipxe generator
    api/                            REST + SSE
  web/                              Svelte UI (embedded)
  assets/                           pinned iPXE + wimboot (fetched + checksum-verified at build)
  deploy/  docker-compose.yml  install.sh  easypxe.service
  docs/
  LICENSE (MIT)  THIRD_PARTY.md  README.md
```

## Phases

**0. Spikes (lab, Proxmox VMs SeaBIOS + OVMF, plus one physical PC)**
- proxyDHCP next to an existing DHCP server: BIOS, UEFI, UEFI HTTP boot reach the iPXE menu
- wimboot with an unmodified Win11 `boot.wim` plus injected `winpeshl.ini`/`install.cmd`
- WinPE maps the Samba share and starts `setup.exe /unattend` end to end
- Linux: Ubuntu (casper + `url=`), Debian netboot, Rocky (`inst.repo=`) reach their installer
- Exit: a Win11 VM installs unattended from a hand-written config; the three Linux families boot.

**1. Core**
- Go skeleton, env config, login, HTTPS UI shell, SQLite
- TFTP + HTTP boot server, proxyDHCP, generated boot menu with "local disk" entry
- Dockerfile, compose, GHCR build
- Exit: VMs boot into the easypxe menu with the container.

**2a. Windows**
- Image import (upload, URL, watched folder), 7z extract with progress, edition list
- Samba supervisor, unattend profile form + XML preview + override, `install.cmd`
- Menu entries for Windows (auto and manual), Win11 bypass, finished callback
- Exit: Win10 and Win11 install unattended in UEFI and BIOS VMs, all set up in the UI.

**2b. Linux**
- Distro detection on import, Debian netboot download, `sanboot` fallback
- Linux profiles: autoinstall, preseed, kickstart from one form, raw override
- Exit: Ubuntu, Debian and Rocky install unattended in UEFI and BIOS VMs.

**3. Network + observability**
- Full DHCP mode with leases, DHCP detection, port/conflict checks
- Boot log, live logs, dashboard status
- Exit: works on an isolated switch with no other DHCP.

**4. Release**
- `install.sh` + systemd, uninstall
- README (quick start, network modes, security notes, AI use disclosed), THIRD_PARTY.md, screenshots
- multi-arch image, GitHub release v0.1.0

**5. Later (only if needed)**
- Secure Boot (signed iPXE shim, WDS-style fallback), WinPE NIC driver injection, netboot.xyz chainload, Windows Server profiles, more Linux families.

## Decisions (11.12.2026)

1. Linux installers are in v1 (phase 2b).
2. Repo is public from the start: `eliasthecactus/easypxe`, image `ghcr.io/eliasthecactus/easypxe`.
3. Secure Boot is not needed on day one; v1 documents "turn Secure Boot off", phase 5 adds it.

## Phase 0 findings (11.12.2026, lab on Proxmox)

Lab: Proxmox host, temporary bridge without physical port, LXC "router" (dnsmasq DHCP + NAT, no PXE options), LXC "srv" running the spike (`spike/pxespike`, proxy mode, bound to the lab interface) + Samba, test VMs q35 with e1000e NIC and SATA disk (OVMF without Secure Boot, and SeaBIOS). Spike code and templates: `spike/`.

| Test | Result |
|---|---|
| UEFI PXE → proxyDHCP next to another DHCP server → TFTP `ipxe.efi` → iPXE → proxyDHCP again → HTTP `boot.ipxe` menu | works |
| BIOS (SeaBIOS) → menu | works, but QEMU's NIC ROM already is iPXE, so the `undionly.kpxe` chainload from a vendor PXE ROM is untested (needs a physical PC) |
| Windows 11 24H2: wimboot + stock `boot.wim` from the ISO + injected `winpeshl.ini`/`install.cmd` → SMB mount → firmware detection → `sources\setup.exe /unattend` | WinPE to "Installing Windows" in under 60 s, no prompt, disk 0 partitioned by the unattend |
| Windows 11 24H2 full run (UEFI) | menu pick → logged-on desktop in about 14 min; the FirstLogonCommands callback reached the spike (`os=windows WINDOWS-69A2E19`) |
| UEFI HTTP boot (firmware HTTPv4 entry, arch 16) | worked by accident: after "exit" OVMF tried HTTP boot, got `ipxe.efi` over HTTP and reached the menu |
| Debian 13 netboot + preseed (BIOS) | installed in about 2 min, callback received, "Boot from local disk" (`sanboot 0x80`) boots the installed system |
| AlmaLinux 9.3 DVD, extracted, `inst.repo=` + kickstart over HTTP (BIOS) | installed (344 packages from the extracted ISO), callback received, boots from disk via the menu |
| Ubuntu 24.04.3 server, `url=` ISO + autoinstall via `ds=nocloud;s=` (UEFI, 8 GB RAM) | installed, callback received; `;` in the iPXE kernel line is fine |
| Full DHCP mode (lab router's DHCP stopped) + Windows 11 on BIOS with the MBR unattend | spike handed out IP + boot file, WinPE picked the BIOS unattend; desktop + callback after about 10 min (`WINDOWS-QRQEN7U`) |

Notes for the real implementation:
- The first TFTP request from UEFI firmware is a size probe that it aborts on purpose; not an error, do not log it as one.
- iPXE asks TFTP for `autoexec.ipxe` before DHCP; serve nothing, but don't log as an error either.
- Running `sources\setup.exe` (not the root `setup.exe`) starts the classic setup engine that honours the unattend on 24H2.
- Debian's `7zip` package ships `7z`, not `7zz`; detect both.
- Debian rejects the user name `admin` (reserved). The profile form must validate reserved names per family; the lab uses `localadmin`.
- Ubuntu `url=` boot copies the whole ISO into a RAM disk that is half the RAM: the 3.3 GB 24.04.3 server ISO fails with 6 GB RAM ("No space left on device") and works with 8 GB. The UI must show "needs about 2.5 × ISO size RAM" on Ubuntu entries; an NFS or extracted-squashfs path can come later if that hurts.
- UEFI "Boot from local disk" uses `exit`, which returns to the firmware's next boot entry. On Proxmox (net first) OVMF then walks through PXEv6/HTTP before the disk; on real PCs Windows Setup puts "Windows Boot Manager" first, so after install the PC no longer PXE-boots at all. Both are acceptable; README advice for UEFI: disk first in the boot order, PXE via the one-time boot menu (F12). On OVMF the walk through PXEv6 takes minutes.
- WinPE and installed systems send their own DHCP requests without PXE vendor class; in full mode they just get an IP, in proxy mode they are ignored. Correct as is.
- Not tested in the lab (needs real hardware): a vendor PXE ROM chainloading `undionly.kpxe` (VM NIC ROMs already are iPXE), NIC drivers missing in WinPE, Secure Boot.
- WinPE in the Win11 ISO has an e1000e driver but no virtio drivers: VM tests use e1000e + SATA. Real-world NIC driver gaps stay a phase 5 topic.

## Phase 1 status (11.12.2026)

Done, not yet committed or pushed:
- Go server (`cmd/easypxe`, `internal/...`): env config, SQLite store (settings, events, leases), proxyDHCP + full DHCP with persistent leases, TFTP, boot HTTP (`/boot.ipxe`, loaders, `/report`, `/healthz`), generated menu, self-signed HTTPS UI, login with rate limit, CSRF header, SSE live log.
- iPXE pinned to the v2.0.0 release archive, wimboot v2.9.0, SHA-256 checked (`scripts/fetch-assets.sh`); the archive also contains the signed Secure Boot set for phase 5.
- Svelte 5 UI, EN/DE: login, dashboard, network (mode, interface, full DHCP, option 66/67 values, leases), boot menu editor with preview, live log.
- Dockerfile (38 MB image), compose file, Makefile, README, THIRD_PARTY.md.

Tested:
- Unit tests for DHCP replies (proxy, full, NAK, relay destination), lease pool, menu, settings validation, auth.
- Container on an isolated Docker network with `test/pxeprobe` acting as firmware: BIOS (incl. port 4011), UEFI x64, iPXE, UEFI HTTP boot, plain DHCP client ignored; full mode DORA, pool exhaustion, snponly loader; TFTP and HTTP downloads; settings and leases survive a restart; health check; 401/403 on missing session/CSRF header.
- UI in the browser: login (wrong password, then right), dashboard, network validation errors, menu editor + preview, live log.

Not tested: real VMs/hardware against the phase 1 server (the Proxmox lab was deleted after phase 0).

Learned: a fresh install starts in proxyDHCP mode and answers PXE clients right away (seen when running it on a dev Mac). That is the intended "easy" behaviour, but worth a decision: keep proxy as first-start default, or start "off" until the admin picks a mode.

## Phase 2 status (11.12.2026)

Done, not yet committed or pushed:
- Images: upload (16 MB chunks, resumable), URL download, import folder, Debian netboot (SHA256SUMS checked); one import at a time; 7-Zip list and extract with progress; free-space check. Kinds: windows (editions from the WIM XML), ubuntu (ISO kept, kernel/initrd extracted), rhel family (extracted, repo on the ISO), debian netboot, live (live-boot: kernel, initrd, squashfs over `fetch=`), iso (sanboot fallback).
- Built-in Samba (own smb.conf, read-only share, random password, supervised smbd), `install.cmd` per entry, unattend XML per boot (`?fw=efi|pcbios`), GVLK/own key/none, Win11 bypass, local admin, autologon, first-logon commands, finished report.
- Linux profiles: one form renders autoinstall, preseed and kickstart, plus raw overrides; SHA-512 crypt in Go; SSH keys, packages, post script, report.
- Menu entries of type image with edition, profile and extra kernel args; headings; checks that image and profile fit; deleting a used image or profile is refused.
- UI pages Images and Profiles (with preview), menu editor for image entries, dashboard SMB card. Docker image now ships Samba and 7-Zip (127 MB).

Tested in the lab (Proxmox, isolated bridge, router CT with dnsmasq, easypxe as systemd service in a CT, proxyDHCP mode):
- Windows 11 24H2 unattended in UEFI (OVMF) and BIOS (SeaBIOS): disk wiped, Pro edition, KMS key, prefix name (LAB-xxxxx), first-logon command and report. Manual entry opens normal Windows Setup from the share.
- Debian 13 netboot (BIOS), AlmaLinux 9.3 DVD (BIOS and UEFI), Ubuntu Server 24.04.3 (BIOS and UEFI): all unattended, checked over SSH (host name, user with key, sudo/wheel, packages, post script, keyboard, time zone).
- GParted Live as kind live (UEFI): squashfs fetched over HTTP, boots to its setup.
- Container: Samba starts, share readable with the generated credentials.

Fixed on the way: Windows ISOs opened in the ISO9660 view (retry as UDF); `setup.exe` access denied (smb.conf `acl allow execute always`); data dir not traversable for the share user (data dir 0711, database 0600, uploads 0700); kickstart stopped on a missing extra package (`%packages --ignoremissing`); live-boot with empty `ip=` (means "from medium").

Not tested: Windows 10 (no ISO in the lab), Debian netboot on UEFI, Rocky (Alma stands in), physical hardware, the UI pages against the lab server.

Learned: the boot menu default applies to every client. In the lab a VM that rebooted after its install picked up the next test's default; in real use, keep "local disk" as default and choose installs at the menu.

## Phase 3 status (11.12.2026)

Done, not yet committed or pushed:
- Network scan: easypxe sends a plain and a PXE DHCPDISCOVER from its interface (UDP 68, own MAC, repeated at 0/2/4 s because dnsmasq and ISC dhcpd ping before offering) and lists who answers: DHCP servers (offer addresses) and boot servers (boot file, next server). Runs 2 s after a network change, every 15 minutes and on "Scan network". easypxe ignores its own probe.
- Checks on the dashboard (EN/DE, with the English text in the log): no DHCP server in proxy mode, a second DHCP server in full mode (error), another server answering boot clients, "off" mode with or without options 66/67 pointing here, range outside the subnet, less than 5 GB free, 7-Zip missing.
- Busy ports name the program that holds them (from /proc, e.g. "UDP port 67 is used by dnsmasq (pid 812)"); DHCP, TFTP, HTTP boot and SMB try again every 15 s and recover by themselves; each error is logged once.
- Boot clients on the dashboard: MAC, IP, firmware, step (DHCP, loader, menu, starting, installing, finished), chosen entry, installed host name. The menu reports the choice with `imgfetch .../hello?mac=${netX/mac}&entry=...` (failure never blocks the boot); proxy mode learns the IP from the client's DHCPREQUEST to the real server; reports from a new address go to the client that last started an installer. In memory only.

Tested in the lab:
- Scan scenarios: proxy + router DHCP (no problem), router also handing out pxelinux.0 (warning), full mode with router DHCP on (error), proxy without any DHCP server (warning), full without other DHCP (no problem), off with options 66/67 pointing here (ok) and without (warning). Scan found the router 6 of 6 times after adding the repeats (before: about half).
- Ports: distro smbd on 445, python on UDP 67 and 69: errors name the programs, all services start by themselves once the ports are free.
- Exit test: full DHCP mode on the isolated bridge (router DHCP off): Debian 13 installed unattended on the UEFI VM with address, gateway and DNS from easypxe; boot clients table followed it from DHCP to finished and back to "local disk".

Not tested: physical hardware and switches with DHCP snooping, IPv6 PXE, the scan inside Docker (needs host network like DHCP itself).

Learned: on UEFI, "Boot from local disk" hands back to the firmware, which in OVMF tries UEFI HTTP boot next (another round through easypxe, about 20 s) before the disk. Works, but a later improvement could skip boot answers for a client that just chose local disk.

## Phase 4 status (11.12.2026)

Done, not yet committed or pushed:
- `install.sh`: installs Samba and 7-Zip (apt, dnf, zypper, pacman), turns off the distribution's Samba service if it installed it (easypxe runs its own smbd), installs the binary to /usr/local/bin, creates the `easypxe` user, `/etc/easypxe/easypxe.env` (0600, generated admin password) and `/var/lib/easypxe`, a hardened systemd unit, prints URL, password and firewall commands (ufw, firewalld). Run again to update (keeps settings). `--uninstall`, `--purge`, `--version`, `--binary`, `--no-deps`. Downloads are checked against SHA256SUMS.
- `make dist`: Linux amd64 and arm64 tarballs, SHA256SUMS, install.sh. Dockerfile builds per platform with Go cross compilation (`--platform=$BUILDPLATFORM`).
- GitHub workflows: `ci.yml` (web, assets, vet, tests, build, shellcheck) and `release.yml` (tag `v*`: tests, dist, multi-arch image to ghcr.io, GitHub release with the files).
- README rewritten for users (features, install, first steps, modes, ports, configuration, security, limits) with four screenshots from the lab in docs/screenshots. THIRD_PARTY lists Samba and 7-Zip in the image.
- Network setup waits for the interface: if it has no address yet (boot order), easypxe tries again every 10 seconds instead of staying without DHCP.

Tested in the lab:
- install.sh on fresh Debian 13, Ubuntu 24.04 and AlmaLinux 9 containers: service runs, UI answers, distribution Samba disabled; Alma warns that 7-Zip needs EPEL. Update (rc1 to rc2, password kept), uninstall, uninstall --purge.
- From the script-installed server: Windows 11 Pro unattended on UEFI, report "INST-5NUUPB" finished, boot clients table followed it.
- Multi-arch image built locally (amd64 and arm64 both start, smbd and 7zz present). The release workflow itself has not run yet (needs the GitHub repo).

Found: after a container reboot easypxe started before eth1 had its address and stayed without DHCP (fixed with the retry above). A fresh install serves proxyDHCP on the interface with the default route; on a LAN with PXE-first PCs they see the easypxe menu (default "local disk") until the admin picks the right interface or mode.

Open before v0.1.0: create the public repo, commit, push, tag v0.1.0 (runs the release), check the published image and the curl install line once.

## v0.2.0 (11.12.2026)

- Secure Boot: signed shim + signed iPXE from ipxeboot.tar.gz (sb/,
  arm64/sb/), switch on the Network page. Linux entries run
  `shim <distro shim>` before `boot`; wimboot is signed. Images keep their
  shim (Ubuntu/live: efi/boot/bootx64.efi, RHEL: EFI/BOOT/BOOTX64.EFI,
  Debian: bootnetx64.efi); older images get it at start.
- No extra UEFI HTTP boot pass for one minute after "local disk".
- Install history (table installs, CSV), clients survive restarts.
- Backup/import of network, menu, profiles (System page).
- Update hint (GitHub latest release, daily, EASYPXE_UPDATE_CHECK=off).
- Dependabot, SECURITY.md, issue templates, cosign-signed images + SBOM.
- Lab (Proxmox OVMF with Microsoft keys enrolled): Ubuntu 24.04 installed
  with Secure Boot on (mokutil: enabled).

## v0.3 (boot rules and richer profiles, 11.12.2026)

Built: boot rules with test box, local boot after a finished install
(installed table, pending install keeps setup restarts on disk, Reinstall
on menu page and dashboard), Windows profile options below (lists from the
Schneegans generator, scripts via `<Extensions>`), Linux options below.
Not built from this plan: several local users, lockout policy, home
location select, target disk rule for Windows, btrfs and SSD choice,
extra repos.

Lab test (11.12.2026, Proxmox OVMF with Secure Boot):
- Rule on MAC + UEFI started the Windows 11 install with no menu; Setup's
  reboots went to the disk ("install running"), also across an easypxe
  restart (pending state is saved). After the report the PC boots from
  disk ("installed"). Name from serial: LAB-ESTSN0042XY.
- Inside Windows: scripts extracted from Panther\unattend.xml and run in
  specialize; RDP, no auto BitLocker, long paths, RemoteSigned, apps
  removed, 1000 MB recovery with WinRE on, taskbar left, search icon,
  This PC, classic menu, per-user script: all as set. Wi-Fi not testable
  (VM has no Wi-Fi adapter).
- Rule on serial glob DEBSN* installed Debian 13 (LVM, largest disk,
  minimal, NTP, firewall); host name lab-debsn7781; boots from disk after.
- Found and fixed: the stub ran the menu twice when it handed back to the
  firmware (exit 1 started the fallback chain); "+" in SMBIOS values read
  as a space; disk boots during Setup replaced the install's entry name;
  menu PUT without the new keys turned local-after-install off.
- Restarting easypxe while Setup copies the image breaks that install
  (Samba restarts): documented under Limits.

Original plan:

### Boot rules (default entry per device)

- Ordered rule list, first match wins, last rule = global default.
- Match on: MAC or MAC prefix, BIOS/UEFI, architecture, IP range (CIDR),
  and SMBIOS values iPXE knows: manufacturer, product (model), serial,
  UUID, asset tag (glob, e.g. product "HP EliteBook 8*").
- Action: default entry + timeout, or "show menu, no timeout", or "boot
  local disk at once", or "boot entry at once (no menu)".
- How: the menu script first fetches
  `${easypxe}/menu.ipxe?mac=..&platform=..&arch=..&uuid=..&serial=..&mfr=..&product=..`
  and the server picks the default. No DHCP changes needed.
- UI: Bootmenü page gets a "Rules" panel with selects for field and
  action, a test box ("which rule hits this client?") and per client on
  the dashboard: "rule matched".

### Install once, then local disk

- Per entry option "after a successful install, boot this PC from disk"
  (default on for automatic installs).
- The existing `/report` "finished" marks the MAC (and SMBIOS UUID) as
  installed; next boots go straight to local disk (no menu wait) until
  someone clicks "Reinstall on next boot" on the client, or the menu
  key is pressed (keep a short "press M for menu" window).
- Same idea as Foreman's build flag and MAAS deployed state.

### Windows profile (Schneegans generator ideas, MIT, reuse lists with attribution)

- Selects instead of text: UI language (only languages in the image),
  locale + keyboard (embedded lists: UserLocale.json,
  KeyboardIdentifier.json; locale preselects keyboard), time zone
  (TimeOffset.json), home location (GeoId.json), edition (from the WIM).
- Disk: GPT/MBR auto, recovery partition (none / size), target disk rule
  (first, largest, no USB).
- Computer name: prefix + random, prefix + serial number, ask.
- Accounts: several local users with group, password never expires,
  lockout policy.
- Privacy/express settings off, no BitLocker auto-encryption, Remote
  Desktop on, PowerShell execution policy, long paths, Edge first run
  off, widgets/Bing/app suggestions off.
- Bloatware checklist (Bloatware.json, ~60 apps).
- Explorer/taskbar defaults (file extensions, This PC, left taskbar,
  search box style) via the default user hive.
- Wi-Fi profile, script phases (system, first logon, each new user).

### Linux profiles

- Selects: time zone (IANA list), keyboard (xkb layouts), locale.
- Disk: layout (LVM / plain / btrfs), LUKS encryption with passphrase,
  disk choice (largest / SSD / first).
- Install type: minimal / server / desktop (Ubuntu source id, Debian
  tasksel, RHEL environment group).
- Mirror and proxy, NTP servers, automatic security updates,
  extra repos (RHEL: EPEL), several users, SSH password login on/off,
  firewall on with SSH open, SELinux mode (RHEL).
