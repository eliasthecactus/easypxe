# Third-party software

easypxe itself is MIT licensed (see LICENSE). The container image and the
binary also ship the following programs unchanged, as separate works. Their
licences apply to them, not to easypxe.

| Component | Version | Licence | Source |
|---|---|---|---|
| iPXE (`undionly.kpxe`, `ipxe.efi`, `snponly.efi`, ARM64 builds) | v2.0.0 | GPL-2.0-or-later (with UBDL) | https://github.com/ipxe/ipxe/tree/v2.0.0 |
| iPXE Secure Boot builds (`sb/ipxe-shim.efi`: shim signed by Microsoft; `sb/ipxe.efi`, `sb/snponly.efi`: signed iPXE) | v2.0.0 | shim: BSD-2-Clause; iPXE: GPL-2.0-or-later (with UBDL) | https://github.com/ipxe/ipxe/releases/tag/v2.0.0, https://github.com/rhboot/shim |
| wimboot | v2.9.0 | GPL-2.0-or-later | https://github.com/ipxe/wimboot/tree/v2.9.0 |

The container image also contains, installed from Alpine Linux packages:

| Component | Licence | Source |
|---|---|---|
| Samba (`smbd`, `smbpasswd`) | GPL-3.0-or-later | https://www.samba.org |
| 7-Zip (`7zz`) | LGPL-2.1-or-later with unRAR restriction | https://www.7-zip.org |
| Alpine Linux base | various, see the packages | https://alpinelinux.org |

The install script does not ship these: it installs them from your
distribution's package sources.

The iPXE and wimboot binaries come from the official release archives and are verified by
SHA-256 in `scripts/fetch-assets.sh`.

The Windows profile lists in `internal/profiles/winlists/windows.json`
(locales, keyboard layouts, time zones, display languages, removable apps)
are taken from Christoph Schneegans' unattend generator, MIT licence,
"Copyright (c) 2024-2025 Christoph Schneegans",
https://github.com/cschneegans/unattend-generator. The way scripts travel
inside the answer file (`<Extensions>`) follows the same project.

Go modules used by easypxe (all permissive licences): insomniacslk/dhcp
(BSD-3-Clause), pin/tftp (MIT), modernc.org/sqlite (BSD-3-Clause),
golang.org/x/sys and x/net (BSD-3-Clause). Web UI: Svelte (MIT), Vite (MIT).

easypxe never ships Microsoft files. Windows installation media is provided
by the admin.
