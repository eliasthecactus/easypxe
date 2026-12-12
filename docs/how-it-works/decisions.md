# Who gets which boot

Every time a PC loads the menu, easypxe decides what it gets. This page
explains that decision, how easypxe follows a PC through an install, and
how "boot from disk after an install" works.

## The decision

```mermaid
flowchart TD
  A["PC loads /boot.ipxe<br/>with MAC, firmware, SMBIOS"] --> B{"Boot from disk after<br/>a successful install on?"}
  B -- yes --> C{"PC in Installed PCs?"}
  C -- yes --> L["Boot from disk<br/>(key press: menu)"]
  C -- no --> D{"Automatic install started<br/>here less than 3 h ago,<br/>not reported back?"}
  D -- yes --> L
  D -- no --> R
  B -- no --> R{"First enabled rule<br/>whose conditions all match?"}
  R -- "preselect entry" --> M1["Menu, that entry as default,<br/>rule timeout"]
  R -- "start entry" --> S["Start the entry<br/>(key press: menu)"]
  R -- "boot from disk" --> L
  R -- "menu and wait" --> M2["Menu without timeout"]
  R -- "no rule" --> M["Normal menu"]
```

The decision is made per request, with the settings as they are at that
moment: a rule you save applies to the next boot of every PC. The log line
"boot menu sent" names the reason, for example `(rule "New HP laptops")`
or `(installed: boots from disk)`, and the dashboard shows it per PC.

For "start the entry" and "boot from disk" the PC shows a message and waits
four seconds. A key press in that time opens the normal menu: whoever sits
at the PC can always override the decision.

## Following a PC

The dashboard follows each PC through six steps. easypxe sees a PC through
different doors, and links them:

| Step | Seen by | Known about the PC |
|---|---|---|
| **DHCP** | DHCP service | MAC, firmware type; IP only in full mode |
| **Loader** | TFTP or HTTP | IP |
| **In the menu** | `/boot.ipxe` with parameters | MAC, IP, SMBIOS values |
| **Starting** | `/hello` after the choice; then kernel, `boot.wim` or ISO downloads | MAC and IP (linked here) |
| **Installing** | download of `unattend.xml`, `user-data`, `preseed.cfg` or `ks.cfg`; or a restart from disk during an install | IP |
| **Finished** | `POST /report` from the installed system | IP, computer name |

A step only moves forward, except after three minutes without activity (a
new boot starts at DHCP again) or after **Finished**. The list keeps the
last 200 PCs and is saved every 10 seconds and at shutdown, so it survives
restarts.

## Boot from disk after an install

This is what makes unattended installs safe to start automatically. It is
on by default (**Boot from disk after a successful install** on the Boot
menu page).

### While the install runs

When a PC chooses an entry with a profile (an *automatic install*), easypxe
notes it as **pending** for that PC's MAC. Windows Setup restarts two or
three times; a PC with network boot first in its boot order would come back
to easypxe each time. While the install is pending, easypxe sends it to its
disk, with the message "Installing Windows 11 Pro on this PC: booting from
the local disk to continue." The dashboard keeps the PC in **Installing**
(with "local disk").

A pending install expires after 3 hours, or when the PC chooses another
entry, or with **Reinstall**. Pending installs are saved with the boot
clients, so a restart of easypxe does not forget them.

### After the install

At the end of an install, the installed system calls `POST /report` on the
boot port (if the profile has **Report to easypxe when the install is
finished**, the default):

| Installer | When | How |
|---|---|---|
| Windows | first logon (`FirstLogonCommands`) | `Invoke-WebRequest -Method POST …/report?os=windows -Body $env:COMPUTERNAME` |
| Ubuntu | `late-commands` | `curl -X POST --data "$(cat /target/etc/hostname)" …/report?os=ubuntu` |
| Debian | `preseed/late_command` | `wget --post-data=… …/report?os=debian` |
| RHEL family | `%post` | `curl -X POST --data "$(cat /etc/hostname)" …/report?os=rhel` |

easypxe finds the PC by the report's IP address. If no PC has that address
(the installed system got another one), it takes the PC that started an
install most recently, within 3 hours. Then it:

- marks the PC **Finished** on the dashboard, with the computer name,
- adds a line to the **Install history**,
- adds the PC's MAC to **Installed PCs**.

From now on the PC boots from its disk, with the message "This PC was
installed on 2026-12-11: booting from the local disk." **Installed PCs**
keeps up to 20'000 PCs.

### Reinstall

**Reinstall** (per PC on the Boot menu page or the dashboard) removes the
PC from Installed PCs and forgets its pending install. On its next network
boot it gets the rules and the menu again. **Reinstall all** does it for
every PC.

### With the setting off

Installed PCs are still recorded and listed, but they get the rules and the
menu like every other PC. A rule that starts an automatic install then
installs again at every network boot, and easypxe warns you about such a
rule.

## Report endpoint limits

`/report` is on the boot port without a login, like everything a PXE
client uses. It accepts at most 10 reports per minute per IP address and
reads at most 512 bytes. A forged report can mark a PC as installed (it
then boots from its disk) but cannot change anything else. Run easypxe on a
network you trust; see [Security](/reference/security).
