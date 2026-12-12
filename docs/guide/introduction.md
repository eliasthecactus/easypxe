# Introduction

easypxe is a PXE boot server. You run it on one Linux host in the network
you want to install PCs in, open its web page, add installation media and
profiles, and then boot PCs from the network. A PC that boots from the
network gets a menu (or, with a [boot rule](./boot-rules), a decision made
for it) and installs Windows or Linux without anyone answering questions.

## What is in the box

easypxe is one program. It brings every service a network install needs:

| Part | What it does |
|---|---|
| DHCP | answers network boot clients, either next to your DHCP server (proxyDHCP) or as the only DHCP server |
| TFTP | sends the first boot loader (iPXE) to PCs that cannot load over HTTP |
| Boot HTTP server | sends the boot menu, kernels, images and the generated answer files |
| SMB share | read-only share with the extracted Windows images, for Windows Setup |
| Web UI | images, profiles, boot menu, rules, network, logs, backup |

It ships with [iPXE](https://ipxe.org) v2.0.0 (including the Secure Boot
builds) and [wimboot](https://ipxe.org/wimboot) v2.9.0. Samba and 7-Zip
come from your Linux distribution (the container image has both).

## What it installs

| Image | Boots with | Unattended with |
|---|---|---|
| Windows 10 and 11 ISOs (x64) | wimboot and Windows PE, Setup from the SMB share | `autounattend.xml` generated from a Windows profile |
| Ubuntu Server and Desktop ISOs | kernel and initrd, the ISO over HTTP | cloud-init autoinstall |
| Debian 12 and 13 | netboot kernel and initrd from deb.debian.org | preseed |
| RHEL, AlmaLinux, Rocky, CentOS Stream, Fedora ISOs | kernel and initrd, packages from the extracted ISO | kickstart |
| Live systems (GParted, Clonezilla, Debian Live) | kernel, initrd and the squashfs over HTTP | |
| Any other ISO | iPXE `sanboot` | |

## The words used in these docs

**Image**
: Installation media you imported: a Windows ISO, a Linux ISO, Debian
  netboot files or a live system.

**Profile**
: The answers for an unattended install: language, users, disk, apps,
  scripts. One profile can be used by many menu entries.

**Menu entry**
: One line in the boot menu. An image entry combines an image (and for
  Windows an edition) with an optional profile. Without a profile the
  installer asks its questions as usual.

**Boot rule**
: A condition (model, serial number, MAC, IP, ...) and what should happen
  for PCs that match it.

**Boot client**
: A PC that boots from the network. The dashboard follows each one from
  its first DHCP request to "install finished".

## Next

- [Install easypxe](./install)
- [First steps](./first-steps): from an empty server to the first install
- [How it works](/how-it-works/overview): what happens on the wire when a PC
  boots
