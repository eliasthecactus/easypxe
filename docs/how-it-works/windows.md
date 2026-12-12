# Windows installs

A Windows install over the network has two halves: booting Windows PE (the
small Windows of the installer) without a DVD, and running Windows Setup
with an answer file and the image from the network.

```mermaid
sequenceDiagram
  participant PC
  participant H as easypxe HTTP :8080
  participant S as easypxe SMB :445
  PC->>H: wimboot, BCD, boot.sdi, boot.wim
  PC->>H: winpeshl.ini, install.cmd, unattend.xml?fw=efi&serial=…
  Note over PC: wimboot builds a RAM disk,<br/>Windows PE starts
  Note over PC: winpeshl.ini runs install.cmd
  PC->>S: net use Z: \\10.0.0.5\easypxe
  PC->>S: Z:\<image>\sources\setup.exe /unattend:…
  Note over PC: Setup copies install.wim,<br/>restarts (boots from disk)
  Note over PC: specialize: scripts, settings<br/>oobeSystem: account, first logon
  PC->>H: POST /report?os=windows
```

## Booting Windows PE with wimboot

[wimboot](https://ipxe.org/wimboot) is a small boot loader from the iPXE
project. iPXE loads it as the "kernel" and hands it a list of files; wimboot
puts them into a virtual disk and starts the Windows boot manager on it.
From the image easypxe takes `boot/bcd`, `boot/boot.sdi` and
`sources/boot.wim`, and it adds three files of its own:

| File | Where it ends up | What it does |
|---|---|---|
| `winpeshl.ini` | `X:\Windows\System32\winpeshl.ini` | tells Windows PE to run `install.cmd` instead of the Setup window |
| `install.cmd` | `X:\Windows\System32\install.cmd` | starts the network, connects the share, runs Setup |
| `easypxe.xml` | `X:\Windows\System32\easypxe.xml` | the answer file of the profile (only for entries with a profile) |

wimboot is signed for Secure Boot, so Windows boots with Secure Boot on.
Only x64 Windows can be booted this way.

## install.cmd

The script Windows PE runs (generated per menu entry):

```bat
@echo off
title easypxe
echo easypxe: Windows 11 Pro (automatic)
wpeinit
:waitnet
ping -n 2 10.0.0.5 | find "TTL=" >nul
if errorlevel 1 (echo waiting for the network... & goto waitnet)
:mount
net use Z: \\10.0.0.5\easypxe /user:easypxe <share password>
if errorlevel 1 (echo cannot connect to the easypxe share, retrying in 5 s & ping -n 6 127.0.0.1 >nul & goto mount)
rem Windows 11 hardware check bypass
for %%k in (BypassTPMCheck BypassSecureBootCheck BypassRAMCheck BypassCPUCheck BypassStorageCheck) do reg add HKLM\SYSTEM\Setup\LabConfig /v %%k /t REG_DWORD /d 1 /f >nul
echo starting unattended setup
Z:\3f2a9c1d\sources\setup.exe /unattend:X:\Windows\System32\easypxe.xml
if errorlevel 1 (echo setup.exe ended with error %errorlevel% & cmd /k)
wpeutil reboot
```

- `wpeinit` starts the network stack. The script waits until easypxe
  answers a ping, then connects the share, retrying every 5 seconds.
- The **LabConfig** keys skip the Windows 11 hardware check (TPM, Secure
  Boot, CPU, RAM, storage). They are only set when the profile has
  **Skip the Windows 11 hardware check**.
- Without a profile, `setup.exe` starts without `/unattend` and asks all
  its questions.
- If Setup fails, a command prompt stays open for debugging.

## The SMB share

easypxe runs Samba's `smbd` itself, with its own configuration in
`<data>/smb/`. It never touches the host's Samba configuration.

- One share, `easypxe`, read only and hidden from browsing, pointing at
  `<data>/images/`. Each Windows image is a folder in it, named by the
  image ID. Kept ISOs and unfinished imports are hidden from the share.
- SMB 2.1 or newer, no guest access, NetBIOS off, only port 445.
- One user, `easypxe`, with a random password created at the first start
  and stored in the database. `install.cmd` carries it to Windows PE.
- If `smbd` is missing, Windows entries cannot install; the dashboard says
  so. If port 445 is taken, the dashboard names the program.

Windows Setup reads `install.wim` (several GB) from the share and applies
it to the disk. That is the phase in which a restart of easypxe breaks the
install.

## The answer file

The answer file is rendered when the PC loads it, so it can contain values
of this PC:

- `fw=${platform}`: UEFI or BIOS, which decides the partition layout,
- `serial=${serial}`: the serial number, for **computer name from serial
  number**,
- the edition index and EditionID of the menu entry, for `/IMAGE/INDEX` and
  the KMS key,
- the language of the edition, when the profile uses the image's language.

It has three configuration passes and an extension block:

### windowsPE

- `International-Core-WinPE`: Setup language, input locale (locale ID plus
  keyboard layout, for example `0807:00000807`), system and user locale.
- `DiskConfiguration` (with **Wipe disk 0**): wipes disk 0 and creates

  | UEFI | BIOS |
  |---|---|
  | Recovery (if set), EFI 300 MB, MSR 16 MB, Windows (rest) | System 500 MB (active), Recovery (if set), Windows (rest) |

  The recovery partition gets the type ID Windows RE expects, so Setup
  puts WinRE there.
- `ImageInstall`: the edition by index, installed to the Windows
  partition.
- `UserData`: EULA accepted, product key (generic KMS client key of the
  edition, your own, or none).

Without **Wipe disk 0**, Setup asks where to install.

### specialize

- Computer name and time zone.
- `BypassNRO` when OOBE is skipped on Windows 11, so Setup does not insist
  on a network or Microsoft account.
- If the profile uses any option that needs a script: the command that
  extracts the scripts (below), then `specialize.ps1`.

### oobeSystem

- Regional settings again (for the installed system).
- `OOBE`: EULA, OEM registration, online account and wireless pages hidden;
  privacy settings answered.
- The local administrator account and, with **automatic logon**, one
  automatic logon so the first-logon commands run right after the install.
- `FirstLogonCommands`: your commands, `firstlogon.ps1`, and the report to
  easypxe.

### Scripts inside the answer file

Many profile options are not answer file settings but registry changes and
PowerShell. easypxe puts those scripts into the answer file itself, in an
extension block that Windows Setup ignores:

```xml
<Extensions xmlns="https://github.com/eliasthecactus/easypxe">
  <File path="C:\Windows\Setup\Scripts\specialize.ps1">…</File>
  <File path="C:\Windows\Setup\Scripts\user.ps1">…</File>
  <File path="C:\Windows\Setup\Scripts\wifi.xml">…</File>
</Extensions>
```

Setup keeps a copy of the answer file at `C:\Windows\Panther\unattend.xml`.
The first command of the specialize pass reads that copy and writes every
`<File>` to disk:

```powershell
$x=[xml](Get-Content -LiteralPath C:\Windows\Panther\unattend.xml -Raw)
foreach($f in $x.unattend.Extensions.File){ mkdir (Split-Path $f.path) -Force; [IO.File]::WriteAllText($f.path,$f.InnerText) }
```

This is the technique of Christoph Schneegans'
[unattend generator](https://schneegans.de/windows/unattend-generator/).
No second download, no share and no network is needed in the specialize
pass.

| File | Runs | As | Contains |
|---|---|---|---|
| `specialize.ps1` | specialize pass, before the first logon | SYSTEM | machine settings (HKLM), app removal, Wi-Fi profile, default user settings (by loading `C:\Users\Default\NTUSER.DAT`), your setup script; logs to `specialize.log` |
| `user.ps1` | first logon of every new user (RunOnce in the default profile) | that user | settings Windows resets when it creates a profile (Explorer start, taskbar search, context menu), your per-user script |
| `firstlogon.ps1` | first logon of the administrator (FirstLogonCommands) | administrator | your first-logon script |
| `wifi.xml` | specialize | | the WLAN profile for `netsh wlan add profile`, deleted after import |
| `system-custom.ps1`, `user-custom.ps1` | from the two scripts above | | your own scripts from the profile |

Every option and the exact registry value it sets are in the
[Windows profile reference](/reference/windows-profile).

## Restarts and the end

Setup restarts after copying the files. With **Boot from disk after a
successful install** on, easypxe sends the PC to its disk at each restart
(see [decisions](./decisions#while-the-install-runs)). After the specialize
and oobeSystem passes, the administrator logs on automatically once, the
first-logon commands run, and the last one reports to easypxe. The PC is
**Finished**.
