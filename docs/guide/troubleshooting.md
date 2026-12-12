# Troubleshooting

Start with the **Dashboard**: the **Checks** and the step a PC reached in
**Boot clients** usually point to the problem. **Logs** → **Events** with
the source filter shows every request.

## The PC does not get the menu

**No DHCP answer, "No boot filename received", PXE-E51, PXE-E53**

- Is the PC in the same network (VLAN) as easypxe? In proxyDHCP mode
  easypxe must see the PC's DHCP broadcast. For other VLANs add easypxe to
  the DHCP relay, or use mode **Off** with options 66/67. See
  [Install: more than one network](./install#more-than-one-network).
- proxyDHCP needs a real DHCP server that hands out addresses. The check
  "proxyDHCP mode, but no DHCP server answered" says it is missing.
- Is a firewall on the host blocking UDP 67, 69 or 4011? See
  [Ports and firewall](/reference/ports).
- Docker: is the container in `network_mode: host`? Docker Desktop on
  macOS or Windows cannot serve DHCP to your LAN.

**The PC boots from another server (WDS, an old PXE server, a router)**

The check "another server answers network boot clients" names it. Turn PXE
off there, or set mode **Off** and point options 66/67 of your DHCP server
to easypxe.

**Two DHCP servers in full mode**

Never run **Full DHCP** where another DHCP server answers: PCs get
conflicting addresses. The dashboard shows this as an error. Use
proxyDHCP.

**The PC loads iPXE and hangs, or iPXE finds no network (UEFI)**

Some UEFI network cards do not work with iPXE's own drivers. On the
**Network** page, set **UEFI boot loader** to **snponly.efi**: it uses the
firmware's network driver.

**"Security Policy Violation", "Access denied" or a red screen at boot**

Secure Boot is on in the PC. Turn on **Secure Boot** on the **Network**
page. If only some images fail, they have a revoked shim: see
[Secure Boot](/how-it-works/secure-boot#troubleshooting).

**A UEFI PC that chose "Boot from local disk" comes back to the network**

easypxe ignores that PC's network boot requests for a minute after it chose
the local disk, so the firmware goes on to the disk. If the firmware has no
disk entry in its boot order (a fresh PC, or a VM with only network boot),
it has nothing to fall back to. Put the disk in the boot order.

## Windows

**WinPE shows "cannot connect to the easypxe share, retrying"**

- The SMB share is not running. The dashboard shows the **SMB share**
  state: "Not installed" means Samba is missing; a port conflict names the
  program on port 445 (often the distribution's own `smbd`: run
  `systemctl disable --now smbd`).
- A firewall blocks TCP 445 between the PC and easypxe.

**Windows Setup ends with an error after easypxe was restarted or updated**

Setup copies the image from the SMB share in its first phase. A restart of
easypxe in that phase breaks the copy: Setup stops with a generic error,
and its `setupact.log` shows `Error = 59` (an unexpected network error). Click **Reinstall** for the PC and boot it again. Avoid
restarts while PCs are in that phase.

**"This PC can't run Windows 11"**

Turn on **Skip the Windows 11 hardware check** in the profile.

**Setup finds no disk**

Windows PE has no driver for the storage controller. Common on laptops with
Intel RST or VMD: switch the controller to AHCI in the firmware, or turn VMD
off. easypxe does not inject drivers into Windows PE.

**Setup asks for a product key, or stops with a key error**

The generic KMS key fits only the edition it belongs to. If your ISO has an
edition easypxe has no key for, or you use a retail ISO, choose
**No key** (the firmware key is used, or Windows asks later) or enter your
own key.

**Where to look on the PC**

- `X:\Windows\Panther\setupact.log` in Windows PE (Shift+F10 opens a
  command prompt), and `C:\Windows\Panther\setupact.log` later.
- `C:\Windows\Setup\Scripts\specialize.log`: the output of easypxe's setup
  script (app removal, settings, your system script).

## Linux

**Ubuntu stops with a kernel panic or "out of memory"**

Ubuntu loads the whole ISO into RAM. Give the PC about 2.5 times the ISO
size in memory (8 GB for the 3 GB server ISO).

**Debian or a RHEL netinstall stops at the mirror**

They install from the internet. The PC needs internet access, or set a
**Package mirror** and **HTTP proxy** in the profile. For the RHEL family,
import the DVD ISO: easypxe then serves the packages itself.

**"This entry is for x86_64 PCs only"**

An ARM64 PC chose an x64 image. Use a [rule](./boot-rules) with
**Architecture** `arm64` to give those PCs another default.

**Disk encryption: the PC waits at boot**

That is the LUKS passphrase prompt. An encrypted PC cannot start
unattended.

## Install tracking

**The PC finished, but the dashboard does not show "Finished"**

- **Report to easypxe when the install is finished** is off in the
  profile, or your own answer file has no report call.
- The installed system cannot reach the boot port (TCP 8080) of easypxe.
- easypxe links a report to the PC by its IP address. If the installed
  system got another address, easypxe takes the PC that started an install
  most recently (within 3 hours).

**A PC always boots from its disk, but it should install again**

It is in **Installed PCs**. Click **Reinstall** (Boot menu page or
dashboard). The list keeps a PC until you do.

**A PC installs again and again**

A rule starts an automatic install, and **Boot from disk after a successful
install** is off, or the install does not report back. Turn the setting on
and check the report (above).

## Ports and services

**"Port 445 is used by smbd (pid 812)" and similar**

Another program holds a port easypxe needs. The message names it. Stop it,
or (for the web UI and boot ports) move easypxe to other ports with
`EASYPXE_UI_PORT` and `EASYPXE_BOOT_PORT`. DHCP, TFTP and SMB must use
their standard ports. easypxe retries and starts the service as soon as
the port is free.

**The web UI is not reachable**

- `systemctl status easypxe` and `journalctl -u easypxe -n 50`, or
  `docker logs easypxe`.
- easypxe does not start without `EASYPXE_ADMIN_PASSWORD` (at least 8
  characters).
- Behind a reverse proxy that terminates TLS, set `EASYPXE_TLS=off`.

## Virtual machines

- **Proxmox / QEMU:** with OVMF and Secure Boot, use "pre-enrolled keys"
  (Microsoft keys) for the EFI disk. easypxe is tested with e1000e network
  cards; Windows PE has no VirtIO driver, so a VirtIO card cannot install
  Windows.
- **Serial number in VMs** is often empty, so "computer name from serial
  number" falls back to a random name. On Proxmox, set one with
  `qm set <vmid> --smbios1 serial=<value>`.
- **Hyper-V:** use a Generation 2 VM for UEFI; Generation 1 needs a legacy
  network adapter for PXE.
