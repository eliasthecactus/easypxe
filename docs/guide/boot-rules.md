# Boot rules

Rules decide per PC what happens when it boots from the network. Without
rules every PC gets the same menu. With rules you can, for example:

- install new laptops of one model automatically, without anyone at the
  keyboard,
- send the PCs of one room straight to their disk,
- preselect the Linux installer for a test subnet,
- keep UEFI ARM64 machines from seeing x86 entries as the default.

Rules are on the **Boot menu** page, under the menu entries.

## How a rule works

A rule has a name, conditions ("When") and an action ("Then"):

- **All conditions of a rule must match** (AND). A rule without conditions
  matches every PC ("Always").
- **The first enabled rule that matches wins.** Order the rules from
  specific to general with the arrows.
- **A PC that no rule matches gets the normal menu.**
- Before the rules, easypxe checks whether the PC was
  [installed or is installing](#rules-and-installed-pcs).

## Conditions

iPXE reads these values from the PC's firmware (SMBIOS) and network card and
sends them along when it loads the menu.

| Condition | Value examples | Notes |
|---|---|---|
| **Manufacturer** | `HP`, `Dell*`, `LENOVO` | SMBIOS system manufacturer |
| **Model** | `*EliteBook*`, `OptiPlex 7*` | SMBIOS product name; on Lenovo this is the machine type (`20XW*`) |
| **Serial number** | `5CG*`, `PF3ABCDE` | SMBIOS serial number |
| **MAC address** | `52:54:00`, `00:1a:2b:3c:4d:5e` | a value shorter than a full address is a prefix (vendor part); `-` works as separator too |
| **IP address** | `10.0.20.0/24`, `10.0.0.5`, `10.0.0.10-10.0.0.50` | the address the PC loads the menu from |
| **Firmware** | `bios`, `uefi` | chosen from a list |
| **Architecture** | `x86`, `arm64` | chosen from a list; `x86` covers 32 and 64 bit |
| **System UUID** | `4c4c4544-*` | SMBIOS UUID |
| **Asset tag** | `IT-*` | SMBIOS asset tag, if your vendor tool sets one |

Matching rules for values:

- **Case does not matter**: `hp` matches `HP`.
- `*` matches any number of characters, `?` exactly one. Without wildcards
  the whole value must match: `HP` does not match `HP Inc.`; use `HP*`.
- **Commas separate alternatives**: `*EliteBook*, *ProBook*` matches
  either. Up to 500 characters per condition, up to 10 conditions per
  rule, up to 100 rules.
- A condition never matches a PC that does not report that value. Many
  PCs and VMs report empty or placeholder values (`To be filled by O.E.M.`,
  `Default string`, `0`, an all-zero UUID); easypxe treats those as empty.
- `+` in a value is a plus sign, as in `Standard PC (Q35 + ICH9, 2009)`.

To find out what a PC reports, boot it once from the network: the
dashboard shows its **model** and **serial number**. In the iPXE shell,
`show manufacturer`, `show product`, `show serial` and `show uuid` print
the values.

## Actions

| Action | What the PC does |
|---|---|
| **Show the menu with this entry preselected** | the menu, with this entry as the default; optionally with its own timeout ("after N s"; 0 = the menu's timeout) |
| **Start this entry right away** | no menu: the PC shows a line with the rule's name and starts the entry after 4 seconds; a key press in those 4 seconds opens the menu |
| **Boot from the local disk** | no menu: the PC boots its disk after 4 seconds; a key press opens the menu |
| **Show the menu and wait** | the menu without a timeout, so someone has to choose |

The entry of the first two actions must be enabled.

::: danger Rules that start an install
"Start this entry right away" with an automatic install wipes the disk of
every PC the rule matches, every time it boots from the network. easypxe
warns you about it. Keep **Boot from disk after a successful install** on
(the default): then each PC installs once and boots from its disk
afterwards. Without it, a PC with network boot first would install in a
loop.
:::

## Test the rules

**Test the rules** takes what a PC would report (manufacturer, model,
serial, MAC, IP, firmware, architecture, UUID, asset tag) and shows what it
would get, for example:

- `Rule "New HP laptops": Start this entry right away, Windows 11 Pro (automatic)`
- `No rule matches: the PC gets the normal menu`
- `Installed PC: Boot from the local disk`

The test uses the rules as they are on the page, before you save.

## Rules and installed PCs

With **Boot from disk after a successful install** on, easypxe decides in
this order:

1. The PC reported a finished install: **boot from disk**.
2. An automatic install was started on the PC less than 3 hours ago and
   has not reported back yet (Windows Setup restarts several times):
   **boot from disk**.
3. The first matching rule.
4. The normal menu.

**Reinstall** (Boot menu page, **Installed PCs**, or the dashboard) removes
a PC from steps 1 and 2. **Reinstall all** does it for every PC. Details in
[Who gets which boot](/how-it-works/decisions).

## Examples

**Install new HP laptops automatically**

| When | Then |
|---|---|
| Manufacturer `HP*`, Model `*EliteBook 8*` | Start this entry right away: *Windows 11 Pro (automatic)* |

Unbox, plug in the network cable, press F12, choose network boot. The laptop
installs, reboots from its disk, and the next network boot starts Windows
from the disk too.

**Classroom PCs always boot their disk**

| When | Then |
|---|---|
| IP address `10.0.30.0/24` | Boot from the local disk |

Someone at the PC can still press a key within 4 seconds to get the menu.

**Lab VMs get Linux by default**

| When | Then |
|---|---|
| MAC address `52:54:00, bc:24:11` | Show the menu with this entry preselected: *Ubuntu (automatic)*, after 10 s |

**Only one machine**

| When | Then |
|---|---|
| Serial number `PF3ABCDE` | Show the menu and wait |
