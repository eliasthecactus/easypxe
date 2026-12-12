# Images

An image is installation media that easypxe prepared for network boot.

![Images page](../screenshots/images.png)

## Adding an image

| Way | How it works |
|---|---|
| **Upload** | The browser sends the ISO in chunks. If the connection breaks, choose the same file again and the upload continues where it stopped. Unfinished uploads are deleted after 24 hours. |
| **From URL** | easypxe downloads the ISO over HTTP or HTTPS itself, for example from the vendor's website. |
| **Import folder** | Copy ISOs into `<data>/import` on the server (`/var/lib/easypxe/import` with the install script, `./data/import` with the compose file) and click **Import**. The file is moved into the image, so it disappears from the folder. |
| **Debian netboot** | Choose Debian 13 (trixie) or 12 (bookworm). easypxe downloads the netboot kernel, initrd and Secure Boot shim from deb.debian.org and checks them against the release's `SHA256SUMS`. |

Imports run one after another in the background. The list shows the phase
(waiting, downloading, analysing, extracting, finishing) and the progress.
You can cancel a running import. An import that a restart interrupted is
marked as failed; delete it and start again.

## What easypxe does with an ISO

easypxe lists the files of the ISO with 7-Zip and decides what it is by the
files it contains:

| Found in the ISO | Detected as | What is kept |
|---|---|---|
| `sources/boot.wim` and `sources/install.wim` (or `.esd`, `.swm`) | **Windows** | the whole ISO, extracted (for the SMB share) |
| `casper/vmlinuz` and `casper/initrd` | **Ubuntu** | the ISO file, plus kernel, initrd and the Secure Boot shim extracted |
| `images/pxeboot/vmlinuz` and `images/pxeboot/initrd.img` | **RHEL family** (RHEL, AlmaLinux, Rocky, CentOS Stream, Fedora) | the whole ISO, extracted (it is the package repository of the install) |
| `live/filesystem.squashfs` with a kernel and initrd in `live/` | **Live system** (GParted, Clonezilla, Debian Live) | kernel, initrd, squashfs and shim extracted |
| anything else | **ISO (boot only)** | the ISO file, booted with iPXE `sanboot` |

After that easypxe reads details for the name and the menu:

- **Windows**: every edition in `install.wim` with its index, name,
  EditionID, languages, architecture and build. The build gives the name,
  for example "Windows 11 24H2 de-DE". Only x64 Windows can be booted
  (wimboot).
- **Ubuntu**: name and architecture from `.disk/info`.
- **RHEL family**: name, version and architecture from `.treeinfo`. A
  netinstall ISO (without `repodata/`) gets a note: it installs only with
  internet access. Use the DVD ISO for installs without internet.
- **Linux kinds**: the distribution's signed shim, and its SBAT
  generation. Shims from before 2024 are revoked, and the image gets a
  warning for Secure Boot. See [Secure Boot](/how-it-works/secure-boot).

Debian **ISOs** boot as a plain ISO; for unattended Debian installs add
**Debian netboot** instead.

## Disk space and memory

- Extracted images (Windows, RHEL family) need about the size of the ISO.
  easypxe refuses to start the extraction with less than that free.
- Ubuntu loads the whole ISO into the PC's memory. The PC needs about 2.5
  times the ISO size in RAM (about 8 GB for a 3 GB server ISO). The image
  shows this as a note.

## Rename, delete

Each image can be renamed; backups find images by this name. An image
that a menu entry uses cannot be deleted: easypxe names the entries, and
you change or remove them first. Deleting an image removes its files (and
cancels its import, if it is still running).

## Where images live

`<data>/images/<id>/`. The ID is 8 hexadecimal characters. Windows images
are the content of the ISO; Ubuntu and plain ISOs keep `image.iso` there.
See [Data directory](/reference/data-directory).
