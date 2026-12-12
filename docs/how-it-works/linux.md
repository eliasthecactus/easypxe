# Linux installs

Every Linux image boots the same way: iPXE loads the distribution's kernel
and initrd over HTTP and starts the kernel with arguments that tell the
installer where to find the rest and, with a profile, where its answer file
is. What differs is where the packages come from and what the answer file
looks like.

| Image | Kernel and initrd | Installer reads packages from | Answer file | Format |
|---|---|---|---|---|
| Ubuntu | `casper/vmlinuz`, `casper/initrd` from the ISO | the ISO, loaded into RAM over HTTP; extra packages from the internet | `/l/<entry>/user-data` | cloud-init autoinstall |
| Debian netboot | `linux`, `initrd.gz` from deb.debian.org | the internet (deb.debian.org or your mirror) | `/l/<entry>/preseed.cfg` | preseed |
| RHEL family | `images/pxeboot/vmlinuz`, `initrd.img` | the extracted ISO over HTTP (`/img/<image>/`) | `/l/<entry>/ks.cfg` | kickstart |
| Live system | kernel and initrd from `live/` | `live/filesystem.squashfs` over HTTP | | |

`<entry>` is the ID of the menu entry: the answer file belongs to the entry,
so one profile can serve several images.

## Ubuntu

```ipxe
kernel ${easypxe}/img/<id>/casper/vmlinuz initrd=initrd ip=dhcp url=${easypxe}/iso/<id>.iso autoinstall ds=nocloud;s=${easypxe}/l/<entry>/ cloud-config-url=/dev/null ---
initrd -n initrd ${easypxe}/img/<id>/casper/initrd
```

- `url=` makes the Ubuntu initrd download the whole ISO into RAM and boot
  from it. That is why the PC needs about 2.5 times the ISO size in memory.
- `ds=nocloud;s=…/` points cloud-init to the entry's folder; it loads
  `user-data`, `meta-data` and `vendor-data` from there.
- `autoinstall` on the kernel line starts the install without the "Continue
  with autoinstall?" question.
- `cloud-config-url=/dev/null` stops cloud-init from waiting for another
  data source.
- Without a profile, the same line without the three arguments boots the
  normal Ubuntu installer.

## Debian netboot

```ipxe
kernel ${easypxe}/img/<id>/linux initrd=initrd.gz auto=true priority=critical url=${easypxe}/l/<entry>/preseed.cfg locale=en_US.UTF-8 keymap=ch hostname=debian-4k7qx domain=local netcfg/choose_interface=auto ---
initrd -n initrd.gz ${easypxe}/img/<id>/initrd.gz
```

The Debian installer asks for language, keyboard and network before it
loads the preseed file. Those answers go on the kernel line
(`auto=true priority=critical` plus locale, keymap, host name). The
preseed file has the rest. easypxe fetched `linux` and `initrd.gz` from
deb.debian.org when you added the image and checked them against the
release's `SHA256SUMS`.

## RHEL, AlmaLinux, Rocky, CentOS Stream, Fedora

```ipxe
kernel ${easypxe}/img/<id>/images/pxeboot/vmlinuz initrd=initrd.img inst.repo=${easypxe}/img/<id>/ ip=dhcp inst.ks=${easypxe}/l/<entry>/ks.cfg
initrd -n initrd.img ${easypxe}/img/<id>/images/pxeboot/initrd.img
```

The extracted DVD ISO is a complete package repository. Anaconda installs
from it over HTTP (`inst.repo` and `url --url=` in the kickstart), so no
internet access is needed. A netinstall ISO has no packages; Anaconda then
needs the internet.

## Live systems and plain ISOs

Live systems (GParted, Clonezilla, Debian Live) use live-boot's HTTP fetch:

```ipxe
kernel ${easypxe}/img/<id>/live/vmlinuz initrd=initrd.img boot=live components union=overlay noeject fetch=${easypxe}/img/<id>/live/filesystem.squashfs
```

Any other ISO is booted with `sanboot ${easypxe}/iso/<id>.iso`: iPXE
emulates a CD drive over HTTP. That works for many small rescue ISOs, but
not for systems that look for their CD after the kernel started.

## The answer file and post.sh

What the profile options become in each format is listed in the
[Linux profile reference](/reference/linux-profile). Some options cannot be
expressed in all three formats the same way, so easypxe adds a script,
`/l/<entry>/post.sh`, that runs as root in the installed system at the end:

- the host name from the serial number,
- time servers (systemd-timesyncd or chrony),
- the firewall (ufw),
- on Debian: the SSH keys of the user,
- your **Commands after the install**.

| Installer | How post.sh runs |
|---|---|
| Ubuntu | `late-commands`: download to `/target/tmp`, run with `curtin in-target`, with the serial number as `$1` |
| Debian | `preseed/late_command`: download to `/target/tmp`, run with `in-target`, with the serial number as `$1` |
| RHEL family | not used: the same lines go into the kickstart's `%post` |

The serial number comes from `/sys/class/dmi/id/product_serial` in the
installer. The last command of each installer reports to easypxe (see
[decisions](./decisions#after-the-install)).

## Target disk

- **First disk**: easypxe names no disk, and the installer makes its
  own choice. For the RHEL family that means `clearpart --all`: Anaconda
  clears **all** disks and `autopart` may use all of them. Use **Largest
  disk** on PCs with more than one disk.
- **Largest disk (no USB)**: autoinstall uses `match: {size: largest}`. For
  Debian (`partman/early_command`) and kickstart (`%pre`), easypxe adds a
  small shell snippet that lists `/sys/block`, skips removable, USB, loop,
  RAM, CD, zram, device mapper and RAID devices, and picks the largest of
  the rest.

The target disk is always wiped.
