# Limits

What easypxe does not do (yet), and what has only been tested in some
setups.

## Not supported

- **IPv6.** DHCPv6 and IPv6 network boot are not supported.
- **32-bit UEFI** PCs get no answer.
- **Windows on ARM** and 32-bit Windows: wimboot boots x64 Windows only.
- **Driver injection.** Windows PE uses the drivers of the ISO's
  `boot.wim`. PCs whose network or storage controller it does not know
  cannot install (often Intel VMD/RST on laptops: switch to AHCI).
- **Per-PC profiles.** A profile belongs to a menu entry. Differences per PC
  come from rules (which entry a PC gets) and from the serial number (the
  computer name).
- **Domain join** in the answer file. Use the first-logon script, or join
  the PC with your management tool afterwards.
- **Several admin accounts** or roles.
- **High availability.** One easypxe per network.

## Known behaviour

- **Restarts during installs.** Restarting or updating easypxe breaks
  installs that are copying files from it at that moment (Windows Setup
  over SMB, the RHEL family over HTTP). Click **Reinstall** for those PCs
  and boot them again.
- **Ubuntu needs RAM** for the whole ISO (about 2.5 times its size).
- **Debian and RHEL netinstall** need internet access (or a mirror and
  proxy).
- **Secure Boot** needs PCs that trust the Microsoft UEFI CA 2011, and
  current distribution ISOs (shim 15.8 or newer). Plain ISOs do not boot
  with Secure Boot on.
- **Encrypted Linux installs** wait for the passphrase at every boot.
- **Full DHCP** serves only the subnet of its interface; relayed requests
  are ignored.

## Tested

In virtual machines on Proxmox (SeaBIOS and OVMF, with and without Secure
Boot):

- Windows 11 24H2, UEFI and BIOS, unattended and manual; in v0.3 with
  scripts, app removal, recovery partition, computer name from the serial
  number, a boot rule and boot from disk after the install
- Ubuntu Server 24.04.3 (autoinstall), BIOS and UEFI
- Debian 13 netboot (preseed), BIOS and UEFI with Secure Boot; in v0.3
  started by a rule on the serial number
- AlmaLinux 9 DVD (kickstart), BIOS and UEFI
- GParted Live (UEFI)

Not tested yet: Windows 10, Rocky Linux, physical hardware (including the
`undionly.kpxe` chain from a vendor PXE ROM, since QEMU's network ROM is
already iPXE).

Reports from real hardware are welcome: open an
[issue](https://github.com/eliasthecactus/easypxe/issues) with the model,
the firmware mode and what happened.
