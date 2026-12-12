# Overview

This section explains what easypxe does on the network and on the PC, from
the first DHCP packet to the installed system. You do not need it to use
easypxe, but it helps when something does not work, when you design a
network around it, or when you want to change easypxe.

## The parts

```mermaid
flowchart LR
  subgraph PC["PC (firmware, then iPXE, then installer)"]
  end
  subgraph easypxe["easypxe (one process)"]
    DHCP["DHCP / proxyDHCP<br/>UDP 67, 4011"]
    TFTP["TFTP<br/>UDP 69"]
    HTTP["Boot HTTP<br/>TCP 8080"]
    SMB["smbd (Samba)<br/>TCP 445"]
    UI["Web UI and API<br/>TCP 8443"]
    DB[("SQLite<br/>easypxe.db")]
    IMG[("images/")]
  end
  Router["Your DHCP server<br/>(router, Windows Server)"]
  Admin["Browser"]

  PC -- "1 address" --> Router
  PC -- "1 boot file" --> DHCP
  PC -- "2 iPXE" --> TFTP
  PC -- "3 menu, kernels, answer files" --> HTTP
  PC -- "4 Windows Setup files" --> SMB
  Admin --> UI
  UI --- DB
  HTTP --- IMG
  SMB --- IMG
```

| Part | Package | What it does |
|---|---|---|
| DHCP | `internal/dhcp` | answers boot clients (proxyDHCP) or all clients (full mode); scans the network for other servers |
| TFTP | `internal/tftpd` | serves the iPXE loaders to PCs that load the first file over TFTP |
| Boot HTTP | `internal/boothttp` | serves `boot.ipxe`, the menu, wimboot, kernels, image files and generated answer files; receives "install finished" reports; no login |
| Menu | `internal/menu` | turns the menu settings and the decision for a PC into an iPXE script; matches boot rules |
| Profiles | `internal/profiles` | renders `autounattend.xml`, autoinstall, preseed and kickstart |
| Images | `internal/images` | imports ISOs with 7-Zip, detects their kind, reads Windows editions, finds Secure Boot shims |
| SMB | `internal/smb` | runs Samba's `smbd` with its own configuration: one read-only share over `images/` |
| Clients | `internal/clients` | follows each PC through the boot steps, remembers pending installs |
| Web UI | `web/` (Svelte), `internal/app` | the admin pages and their JSON API, with login |
| Store | `internal/store` | SQLite: settings, profiles, image list, events, leases, install history, installed PCs |

The web UI and the boot services are separate listeners. The boot port
never serves the admin API, and the admin port needs a login for
everything but the login itself.

## The path of one install

1. **DHCP.** The PC asks for an address. Your DHCP server gives it one;
   easypxe adds where to load the boot loader from. (In full mode easypxe
   does both.)
2. **Loader.** The firmware loads iPXE from easypxe over TFTP (or HTTP for
   UEFI HTTP boot).
3. **Menu.** iPXE asks DHCP again, now as iPXE, and is sent to
   `boot.ipxe` on the boot HTTP server. It loads the menu with its MAC,
   firmware, architecture and SMBIOS values. easypxe decides (installed?
   install running? a rule?) and returns the menu for this PC.
4. **Choice.** The PC (or a person) chooses an entry. iPXE tells easypxe
   which (`/hello`), then loads the entry's files.
5. **Installer.** Windows PE (through wimboot) or the Linux installer
   starts and loads its answer file from easypxe. Windows Setup reads the
   image from the SMB share; Linux installers read from HTTP or the
   internet.
6. **Restarts.** During the install the PC may boot from the network again.
   easypxe sends it to its disk, so the install continues.
7. **Report.** At the end, the installed system posts to `/report`.
   easypxe marks the PC as installed; from now on it boots from its disk.

Each step in detail: [Network boot, step by step](./boot-flow).
