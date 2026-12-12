# Dashboard and logs

## Dashboard

The dashboard answers two questions: does the server work, and what are the
PCs doing?

![Dashboard](../screenshots/dashboard.png)

**Services** shows DHCP, TFTP, HTTP boot, the SMB share and the web UI,
each with its state. If a port is taken by another program, the card names
it, for example `smbd (pid 812)`. easypxe keeps trying and starts the
service by itself once the port is free.

**Network** shows the interface, server IP, subnet, boot URL, DHCP mode,
active leases (full DHCP mode) and free disk space.

**Checks** lists problems easypxe found:

| Check | Meaning |
|---|---|
| proxyDHCP, but no DHCP server answered | PCs get no address. On a network without a DHCP server, use full DHCP mode. |
| full DHCP, but another DHCP server answers | two DHCP servers hand out conflicting addresses. Use proxyDHCP or turn the other one off. |
| DHCP off, and no DHCP server sends boot clients anywhere | set options 66 and 67 on your DHCP server |
| another server answers network boot clients | for example a WDS server or a router with PXE options: PCs may boot from it instead |
| address range not in the subnet | full DHCP mode: the range does not fit the interface |
| low disk space | less than 5 GB free for images |
| 7-Zip is not installed | ISO imports are not possible |

**Scan network** sends two DHCP discovers (a normal one and one that looks
like a PXE client) and lists every server that answers: whether it offers
addresses, whether it answers boot clients, and what boot file it hands
out. easypxe scans after every network change and every 15 minutes; the scan is how
the checks above know about other servers.

### Boot clients

Every PC that boots from the network appears in **Boot clients**, newest
first, with its MAC, IP, firmware (BIOS, UEFI x64, ...), model, serial
number, the matched rule and the step it reached:

| Step | Reached when |
|---|---|
| **DHCP** | easypxe answered its DHCP request |
| **Loader** | it loaded iPXE over TFTP or HTTP |
| **In the menu** | iPXE loaded the boot menu |
| **Starting** | an entry was chosen, and the kernel, `boot.wim` or ISO is loading |
| **Installing** | the installer fetched its answer file, or (during a Windows install) the PC restarted from its disk |
| **Finished** | the installed system reported back |

A PC that restarts the whole chain after a few minutes starts again at
DHCP. The list keeps the last 200 PCs and survives restarts of easypxe.
**Reinstall** on a finished PC gives it the menu again on its next boot.

How the steps are detected: [Who gets which boot](/how-it-works/decisions#following-a-pc).

## Logs

**Logs** → **Events** is the server's event log: every DHCP answer, file
sent, menu choice, import step and error, with time, source, client and
message. Filter by source:

| Source | Events |
|---|---|
| `dhcp` | offers and acks to boot clients, leases (full mode), ignored requests |
| `tftp` | loaders sent over TFTP |
| `http` | menu sent (with the rule or decision), entry chosen, kernels, images and answer files sent, files not found |
| `report` | "install finished" reports |
| `images` | import queued, ready, failed, deleted |
| `smb` | share started, stopped, errors |
| `system` | start, settings changed, network changes, reinstall |

**Live** follows new events as they happen. easypxe keeps the last 5'000
events.

**Logs** → **Install history** lists every reported install: time, computer
name, MAC, IP, menu entry and firmware. **Download CSV** exports it for a
spreadsheet. The history keeps the last 10'000 installs.

## Where else to look

- The service log: `journalctl -u easypxe` (install script) or
  `docker logs easypxe`.
- Windows: `C:\Windows\Panther\setupact.log` (Setup) and
  `C:\Windows\Setup\Scripts\specialize.log` (easypxe's setup script).
- Ubuntu: `/var/log/installer/` in the installed system.
- Debian: `/var/log/installer/syslog`.
- RHEL family: `/root/anaconda-ks.cfg` and `/var/log/anaconda/`.
