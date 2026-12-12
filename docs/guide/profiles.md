# Profiles

A profile answers the installer's questions, so that an install runs without
anyone at the PC. There are two kinds:

- **Windows profile**: becomes the `autounattend.xml` of Windows Setup.
- **Linux profile**: one form for three installers. easypxe renders it as
  Ubuntu autoinstall, Debian preseed or kickstart (RHEL family), depending
  on the image of the menu entry.

![Profiles page](../screenshots/profiles.png)

A profile belongs to menu entries, not to PCs. Every PC that boots an
entry gets the same answers; what differs per PC (the computer name from
the serial number, UEFI or BIOS partitioning) is filled in when the PC
loads its answer file.

## Working with profiles

- **New Windows profile** / **New Linux profile** start from sensible
  defaults (Swiss German keyboard, Zurich time zone, user `localadmin`).
  Change them to your needs.
- Every choice that has a fixed set of values is a list: languages,
  locales, keyboards, time zones, apps. The lists for Windows come from
  Christoph Schneegans'
  [unattend generator](https://github.com/cschneegans/unattend-generator)
  (MIT).
- **Preview** shows the generated file. For Windows, pick an image to see
  the edition's language and KMS key; choose UEFI or BIOS for the disk
  layout. For Linux, choose autoinstall, preseed or kickstart.
- The Linux user's password is stored and served only as a SHA-512 crypt
  hash; leave the field empty ("Unchanged") to keep it. Windows Setup needs
  the administrator password in plain text in the answer file, so it is
  stored as it is. The same goes for the LUKS passphrase and the Wi-Fi
  password.
- A profile that a menu entry uses cannot be deleted.

## Windows profile at a glance

| Section | Options |
|---|---|
| Language and region | display language (or the image's), locale, keyboard, time zone |
| Setup | product key (generic KMS client key, own key, none), wipe disk 0, Windows 11 hardware check bypass, skip OOBE, computer name (prefix plus random suffix or serial number), recovery partition |
| Account | local administrator, password, never-expiring passwords, automatic logon once |
| System | no automatic BitLocker, Remote Desktop, PowerShell scripts, long paths, Edge first run, widgets, suggestions, Bing in Start |
| Desktop and Explorer | file extensions, Explorer opens "This PC", Start button on the left, Task View, classic context menu, taskbar search |
| Remove apps | about 60 apps and features, removed for all users during setup |
| Wi-Fi | one network for all users |
| Scripts | first-logon commands, PowerShell scripts during setup (SYSTEM), at the first logon, for every new user |
| Report | tell easypxe when the install is finished |
| Expert | your own `autounattend.xml` instead of the form |

Every option, and exactly what it changes in Windows:
[Windows profile reference](/reference/windows-profile).

## Linux profile at a glance

| Section | Options |
|---|---|
| Language and region | locale, keyboard, time zone |
| Host | host name prefix, random suffix or serial number |
| Account | user (with sudo), password, SSH public keys |
| Disk | first or largest non-USB disk, LVM or plain, LUKS encryption |
| Software | minimal, server or desktop, extra packages, mirror, proxy |
| System | time servers, automatic security updates, firewall with SSH open, SELinux mode |
| Post install | commands run as root in the installed system |
| Report | tell easypxe when the install is finished |
| Expert | your own autoinstall, preseed or kickstart file |

Every option, and what it becomes in each installer:
[Linux profile reference](/reference/linux-profile).

## Your own answer file

Under **Expert** you can paste your own file. It replaces the form for that
installer completely (for Linux, per installer: a profile can carry its own
kickstart and still use the form for autoinstall). easypxe replaces these
placeholders:

| Placeholder | Windows | Linux |
|---|---|---|
| <code v-pre>{{easypxe}}</code> | boot server URL, for example `http://10.0.0.5:8080` | same |
| <code v-pre>{{computername}}</code> | generated computer name | |
| <code v-pre>{{hostname}}</code> | | generated host name |

To still get the "install finished" report, add the call from the
generated preview to your file, for example in `FirstLogonCommands` or
`%post`. See [Boot server URLs](/reference/boot-urls#report).
