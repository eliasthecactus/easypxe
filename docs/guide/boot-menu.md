# Boot menu

Every PC that boots from the network loads the boot menu, unless a
[boot rule](./boot-rules) or the
[install tracking](/how-it-works/decisions#boot-from-disk-after-an-install)
decides for it.

![Boot menu page](../screenshots/menu.png)

## Menu settings

| Setting | Meaning |
|---|---|
| **Menu title** | the heading iPXE shows, 1 to 60 characters |
| **Timeout** | seconds until the default entry starts; `0` waits for a choice (at most 3600) |
| **Default entry** | the entry that is preselected and starts after the timeout; must be enabled and cannot be a heading |

Keep **Boot from local disk** as the default. A PC that has network boot
first in its boot order then starts its own system after the timeout, and
nobody installs a PC by accident.

## Entry types

| Type | What it does |
|---|---|
| **Install from image** | boots an imported image: the Windows or Linux installer, a live system or an ISO, with an optional profile |
| **Boot from local disk** | hands the PC back to its firmware (UEFI) or boots the first disk (BIOS) |
| **iPXE shell** | the iPXE command line, for debugging; `exit` returns to the menu |
| **Reboot** | restarts the PC |
| **Custom iPXE commands** | your own iPXE script lines (up to 16 KB) |
| **Heading** | a line that groups entries, not selectable |

Each entry has an **ID** (lowercase letters, digits and dashes, at most 32;
IDs starting with `easypxe` are reserved), a **Label** (what the PC shows),
and an **Enabled** switch. Disabled entries are not in the menu, and rules
cannot point to them. A menu holds up to 100 entries.

### Install from image

| Field | Meaning |
|---|---|
| **Image** | an imported image that is ready |
| **Edition** | Windows only: the edition in `install.wim` (Pro, Education, Enterprise, ...) |
| **Profile** | a Windows profile for Windows images, a Linux profile for Ubuntu, Debian and the RHEL family; **None (manual setup)** starts the installer with all its questions. Live systems and plain ISOs take no profile. |
| **Extra kernel arguments** | Linux only: appended to the kernel command line, for example `console=ttyS0` or `nomodeset` (one line, at most 512 characters) |

easypxe marks entries with a profile as **(automatic)** in the list. An
automatic entry wipes a disk, so think about who can pick it: see
[boot rules](./boot-rules) and the default entry above.

### Custom iPXE commands

The lines go into the menu script as they are, followed by a jump to the
error message if they return. The variable `${easypxe}` holds the boot
server URL. For example, to chain another iPXE server:

```ipxe
chain http://pxe.example.com/boot.ipxe
```

## Show iPXE script

**Show iPXE script** renders the menu exactly as a PC gets it (without the
decision of a rule). Use it to check what an entry does. How the script is
built is explained in
[Network boot, step by step](/how-it-works/boot-flow#_5-the-menu).

## What the PC shows

```text
                         easypxe
 Boot from local disk
 Windows
 Windows 11 Pro (automatic)
 Windows 11 Pro (manual)
 Linux
 Ubuntu 24.04 Server (automatic)
 iPXE shell
 Reboot
```

Headings ("Windows", "Linux" above) cannot be selected. Arrow keys choose,
Enter starts. The timeout stops as soon as a key is
pressed.

When a rule or the install tracking starts something automatically, the PC
shows a line like `Rule "New HP laptops": starting Windows 11 Pro.` and
waits four seconds: **pressing any key** opens the menu instead.
