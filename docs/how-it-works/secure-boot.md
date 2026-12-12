# Secure Boot

With Secure Boot on, UEFI firmware starts only boot loaders signed with a key
it trusts. On almost every PC those are Microsoft's keys. A normal iPXE is
not signed by Microsoft, so a PC with Secure Boot on refuses it. easypxe
solves this with a chain of signed loaders.

Turn it on with **Secure Boot** on the **Network** page. It works for PCs
with Secure Boot on and off, and BIOS PCs are not affected, so you can leave
it on.

## The chain

```mermaid
flowchart LR
  FW["UEFI firmware<br/>(Microsoft UEFI CA 2011)"] --> SHIM["iPXE shim<br/>signed by Microsoft"]
  SHIM --> IPXE["signed iPXE<br/>(iPXE project key)"]
  IPXE -- Windows --> WB["wimboot<br/>(signed)"] --> WIN["Windows boot manager<br/>(Microsoft)"]
  IPXE -- Linux --> DSHIM["distribution's shim<br/>(Microsoft)"] --> K["distribution's kernel<br/>(distribution key)"]
```

1. The firmware loads `sb/ipxe-shim.efi` (or `sb/snponly-shim.efi`). The
   iPXE project had this shim signed by Microsoft. It carries the iPXE
   project's key.
2. The shim loads the iPXE build next to it, which is signed with the iPXE
   key. This build is made by the iPXE project and has fewer features than
   the normal one.
3. **Windows**: iPXE loads wimboot, which is signed too, and the Windows boot
   manager, which Microsoft signed. Nothing else is needed.
4. **Linux**: Linux kernels are signed by their distribution, not by the
   iPXE project. So before `boot`, the menu runs iPXE's `shim` command with
   the distribution's own signed shim (`EFI/BOOT/BOOTX64.EFI` from the ISO,
   or `bootnetx64.efi` for Debian netboot):

   ```ipxe
   iseq ${platform} pcbios || shim ${easypxe}/img/<id>/EFI/BOOT/BOOTX64.EFI || goto failed
   boot || goto failed
   ```

   iPXE then starts the distribution's shim, which checks the kernel with
   the distribution's key. With Secure Boot off, iPXE skips the shim.

easypxe finds and keeps that shim when it imports a Linux image. Images
imported before v0.2.0 get it at the next start: from the extracted files
(RHEL family), from the kept ISO (Ubuntu) or downloaded (Debian netboot).
Live images have to be imported again.

## Revoked shims

Old shims had security holes, and current firmware and shims refuse them
through SBAT (a revocation list by "generation"). easypxe reads the SBAT
generation of each image's shim. Shims of generation 3 or lower (shim 15.7
and older, from before 2024) are revoked. Such images get a warning: PCs
with Secure Boot on refuse them with "Security Policy Violation". Example:
the AlmaLinux 9.3 ISO. Import a current ISO of the same distribution.

## What does not work with Secure Boot on

- **Plain ISOs** (`sanboot`): the firmware would have to trust the ISO's
  own boot loader through iPXE, which it does not.
- **Custom entries** that load unsigned files or use commands the signed
  iPXE does not have.
- **PCs that trust only the Microsoft UEFI CA 2023.** The iPXE shim in iPXE
  v2.0.0 is signed with the 2011 CA. New PCs ship with both, but if the
  2011 CA was removed (a revocation update), the shim does not start.

## Tested

Proxmox with OVMF and the Microsoft keys enrolled: Windows 11 24H2, Ubuntu
24.04.3, Debian 13 netboot and AlmaLinux 9 (current ISO) installed with
Secure Boot on. BIOS clients kept working with the switch on.

## Troubleshooting

| What the PC shows | Cause | Fix |
|---|---|---|
| "Security Policy Violation" or "Access denied" right after DHCP | the Secure Boot switch on the Network page is off | turn it on |
| the same, but only for one Linux entry | the image's shim is revoked | import a current ISO |
| "Note: no Secure Boot loader for this image" | a live image imported before v0.2.0 | import it again |
| Windows boots, a custom entry does not | the signed iPXE lacks a command, or the file is unsigned | turn Secure Boot off in the PC for that use |
