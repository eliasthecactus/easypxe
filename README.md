# easypxe

A PXE boot server you set up in five minutes and run from a web page.
Boot a PC from the network, pick an entry, and Windows or Linux installs
itself. One container or one binary brings everything it needs: DHCP,
TFTP, HTTP boot, an SMB share for Windows Setup and the web UI.

**Documentation: [eliasthecactus.github.io/easypxe](https://eliasthecactus.github.io/easypxe/)**
(guide, how network boot works step by step, every profile option).

![Dashboard](docs/screenshots/dashboard.png)

- **Works next to your existing DHCP server.** By default easypxe only
  answers network boot clients (proxyDHCP), so nothing changes on your
  router or Windows Server. For an isolated network it can hand out
  addresses itself.
- **Windows unattended.** Add a Windows 10 or 11 ISO, choose the edition,
  and easypxe writes the answer file: disk layout, product key or KMS key,
  local admin, computer name, language, Windows 11 requirement bypass,
  first logon commands.
- **Linux unattended.** Ubuntu (autoinstall), Debian (preseed, netboot
  straight from deb.debian.org) and RHEL, AlmaLinux, Rocky (kickstart),
  all from one form: user, SSH keys, packages, keyboard, time zone, post
  install script.
- **Live systems and plain ISOs**: GParted, Clonezilla and other live-boot
  images, or any ISO through iPXE sanboot.
- **Everything in the browser.** Images, profiles, the boot menu, network
  mode, logs. No config files, no per-host setup.
- **Tells you what is wrong.** Scans the network for other DHCP and boot
  servers, names the program that blocks a port, shows every boot client
  from DHCP to "install finished", and keeps an install history (CSV).
- **Secure Boot** with the Microsoft-signed shim of iPXE: Windows and the
  Linux installers boot with Secure Boot on.
- BIOS, UEFI x64, UEFI ARM64 and UEFI HTTP boot (iPXE v2.0.0).
- Backup and restore of settings, menu and profiles in one file.
- English and German.

| Images | Profiles | Boot menu |
|---|---|---|
| ![Images](docs/screenshots/images.png) | ![Profiles](docs/screenshots/profiles.png) | ![Boot menu](docs/screenshots/menu.png) |

## Install

easypxe needs a Linux host on the network it serves (a VM or a small box
is enough) and about 10 GB free per Windows image.

### Option 1: install script (systemd)

```sh
curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh
```

The script installs Samba and 7-Zip from your distribution, puts the
binary in `/usr/local/bin`, creates the service `easypxe` and prints the
address and a generated admin password. Settings live in
`/etc/easypxe/easypxe.env`, data in `/var/lib/easypxe`.

Tested on Debian 13, Ubuntu 24.04 and AlmaLinux 9 (enable EPEL first
for 7-Zip). Run the same command again to update. To remove it:

```sh
curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh -s -- --uninstall
```

`--uninstall --purge` also deletes settings and images.

### Option 2: Docker

```yaml
services:
  easypxe:
    image: ghcr.io/eliasthecactus/easypxe:latest
    network_mode: host            # required for DHCP and TFTP broadcasts
    cap_add: [NET_ADMIN, NET_RAW, NET_BIND_SERVICE]
    environment:
      EASYPXE_ADMIN_PASSWORD: change-me-please
    volumes:
      - ./data:/data
    restart: unless-stopped
```

```sh
docker compose up -d
```

Host networking means a Linux host; Docker Desktop on macOS or Windows
cannot serve DHCP to your LAN. Images for amd64 and arm64.

## First steps

1. Open `https://<server>:8443` and sign in as `admin` (the certificate is
   self-signed).
2. **Network**: check the interface and the mode. The dashboard shows
   whether another DHCP server answers and whether it fits the mode.
3. **Images**: upload an ISO, give a download URL, or copy the ISO into
   `<data>/import` and pick it from the list. For Debian, choose the
   release and easypxe fetches the netboot files.
4. **Profiles**: create a Windows or Linux profile (language, users,
   keys). The preview shows the answer file it produces.
5. **Boot menu**: add entries that combine an image (and edition) with a
   profile. Keep "Boot from local disk" as the default. Boot rules (below)
   pick another default or boot for certain PCs.
6. Boot a PC from the network. For PCs with Secure Boot on, turn on
   **Secure Boot** on the Network page (see below).

## Boot rules and installed PCs

Rules on the Boot menu page decide per PC what happens. The first enabled
rule whose conditions all match wins; other PCs get the normal menu.

- Conditions: manufacturer, model, serial number, MAC (or prefix), IP
  (CIDR, address or range), firmware (BIOS/UEFI), architecture, system
  UUID, asset tag. Values take `*` and `?` and comma separated
  alternatives, for example model `*EliteBook*, OptiPlex 7*`.
- Actions: show the menu with an entry preselected (with its own timeout),
  start an entry right away, boot from the local disk, or show the menu
  and wait.
- "Test the rules" shows what a PC would get, before you save.

With **Boot from disk after a successful install** (on by default), a PC
whose profile reported a finished install boots from its disk on later
network boots, and so do the restarts during the install. A key press
still opens the menu. "Reinstall" (Boot menu page or dashboard) gives the
PC the menu again. Combined with a rule that starts an install right away,
new PCs install themselves once and then stay on their disk.

## Profiles

Answer files are generated from the form; every choice is a list where
one exists.

- **Windows**: display language, locale (picks its keyboard), keyboard
  and time zone from full lists; computer name from a prefix plus random
  suffix or the serial number; recovery partition; system settings
  (no automatic BitLocker, Remote Desktop, PowerShell scripts, long paths,
  Edge first run, widgets, suggestions, Bing in Start); Explorer and
  taskbar defaults for new users; about 60 apps to remove; a Wi-Fi
  network; PowerShell scripts during setup, at the first logon and for
  every new user. The scripts travel inside the answer file and are
  written to `C:\Windows\Setup\Scripts` (setup log there:
  `specialize.log`).
- **Linux** (Ubuntu autoinstall, Debian preseed, kickstart): locale,
  keyboard, time zone, host name from the serial number, target disk
  (first or largest non-USB), LVM or plain partitions, LUKS encryption,
  minimal/server/desktop, mirror and proxy, time servers, automatic
  security updates, firewall with SSH open, SELinux mode (RHEL family).
- Expert: replace the generated file with your own.

## Network modes

| Mode | Use it when | What easypxe does |
|---|---|---|
| proxyDHCP (default) | a DHCP server already runs (router, Windows Server) | answers only network boot clients; addresses still come from your DHCP server |
| Full DHCP | isolated network or lab without a DHCP server | hands out addresses from a range you set, plus the boot information |
| Off | you want to set options 66/67 on your own DHCP server | no DHCP at all; the UI shows the values to enter |

Never run full DHCP where another DHCP server answers: the dashboard
reports this as an error.

## Secure Boot

Turn on **Secure Boot** on the Network page. UEFI clients then get the
shim that the iPXE project had signed by Microsoft, which loads the signed
iPXE. It works with Secure Boot on and off.

- **Windows**: wimboot is signed, nothing else to do.
- **Linux** (Ubuntu, Debian netboot, RHEL/Alma/Rocky, live images): iPXE
  loads the distribution's own signed shim, which checks the
  distribution's signed kernel. easypxe keeps that shim when it imports an
  image. Images imported before v0.2.0 get it added at the next start
  (live images: import them again).
- **Old ISOs**: shims from before 2024 (shim 15.7 and older, for example
  AlmaLinux 9.3) are revoked, and firmware refuses them with "Security
  Policy Violation". easypxe marks such images; import a current ISO.
- **Plain ISOs** (sanboot) do not boot with Secure Boot on.
- The signed iPXE is built by the iPXE project with fewer features. If an
  entry with your own iPXE commands stops working, that may be the reason.
- The shim in iPXE v2.0.0 is signed with the Microsoft UEFI CA 2011. PCs
  that only trust the newer 2023 CA cannot boot it yet.

Tested on Proxmox (OVMF with the Microsoft keys enrolled): Windows 11
24H2, Ubuntu 24.04.3, Debian 13 netboot and AlmaLinux 9 (current ISO)
installed with Secure Boot on; BIOS clients keep working with the switch
on.

## Ports

| Port | Use |
|---|---|
| 67/udp | DHCP (proxyDHCP and full mode) |
| 4011/udp | proxyDHCP (UEFI) |
| 69/udp | TFTP (boot loader) |
| 8080/tcp | boot files over HTTP: kernels, images, answer files (no login) |
| 445/tcp | SMB share for Windows Setup (read only) |
| 8443/tcp | web UI (HTTPS) |

If another program holds one of these ports, the dashboard and the log
name it (for example `smbd (pid 812)`), and easypxe starts the service
by itself once the port is free.

## Configuration

Only these settings live in the environment; everything else is set in
the web UI.

| Variable | Default | |
|---|---|---|
| `EASYPXE_ADMIN_PASSWORD` | (required) | at least 8 characters; or `EASYPXE_ADMIN_PASSWORD_FILE` |
| `EASYPXE_ADMIN_USER` | `admin` | |
| `EASYPXE_UI_PORT` | `8443` | web UI |
| `EASYPXE_BOOT_PORT` | `8080` | boot files over HTTP |
| `EASYPXE_TFTP_PORT` | `69` | |
| `EASYPXE_DATA_DIR` | `/data` (`/var/lib/easypxe` with the script) | database, images, certificate |
| `EASYPXE_INTERFACE` | interface with the default route | first start only, then set in the UI |
| `EASYPXE_SERVER_IP` | address of the interface | first start only, then set in the UI |
| `EASYPXE_TLS` | `on` | `off` if a reverse proxy terminates TLS |
| `EASYPXE_TLS_CERT` / `EASYPXE_TLS_KEY` | self-signed | your own certificate |
| `EASYPXE_UPDATE_CHECK` | `on` | asks GitHub once a day for a newer release (only a hint in the UI, never installs); `off` to turn it off |

## Security

- The web UI needs a login; sign-in attempts are rate limited.
- The boot port (8080) serves boot files and answer files without a
  login, as PXE requires. Answer files contain the passwords from your
  profiles (Linux passwords only as hashes). Use easypxe on a trusted
  deployment network and change installation passwords after setup.
- The SMB share is read only, with its own random password; Windows
  Setup gets it through the boot files.
- easypxe ships no Microsoft files. You bring your own installation media
  and licences.

## Backup and updates

The **System** page downloads a backup of the network settings, the boot
menu and the profiles (it contains the profile passwords: keep it safe).
On a new server, import the images first, then the backup: menu entries
find their images by name, and entries whose image is missing are listed
and left out. Images themselves are not part of the backup.

The same page shows whether a newer release exists. To update, run the
install command again, or pull the new image (`docker compose pull &&
docker compose up -d`).

## Limits

- IPv4 only.
- Restarting or updating easypxe breaks installs that are copying files
  from it at that moment (Windows Setup over SMB, the RHEL family over
  HTTP). Click "Reinstall" for those PCs and boot them again.
- Tested in VMs (Proxmox: SeaBIOS and OVMF); reports from real hardware
  are welcome.

## Building

Needs Go 1.27 and Node 24.

```sh
make assets   # pinned iPXE and wimboot, checksums verified
make web      # Svelte UI
make build    # bin/easypxe
make test
make docker   # container image
make dist     # release files: Linux tarballs, SHA256SUMS, install.sh
```

The documentation site lives in `docs/` (VitePress): `cd docs && npm ci &&
npm run dev`. Pushes to `main` that change `docs/` publish it to GitHub
Pages.

## Licence

MIT, see [LICENSE](LICENSE). Bundled iPXE and wimboot are GPL, see
[THIRD_PARTY.md](THIRD_PARTY.md).

## How this was built

easypxe is developed with the help of an AI coding assistant (Claude).
Design decisions, lab tests and releases are reviewed by the maintainer.
