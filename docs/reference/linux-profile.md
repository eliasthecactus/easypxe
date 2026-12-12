# Linux profile

One Linux profile serves three installers. This page lists every option and
what it becomes in Ubuntu autoinstall, Debian preseed and kickstart (RHEL,
AlmaLinux, Rocky, CentOS Stream, Fedora). How the installers are started:
[Linux installs](/how-it-works/linux). **Default** is the value of a new
profile.

## Language and region

| Option | Default | Ubuntu (autoinstall) | Debian (preseed) | RHEL family (kickstart) |
|---|---|---|---|---|
| **Locale** | `en_US.UTF-8` | `locale` | `debian-installer/locale`, and `locale=` on the kernel line | `lang` |
| **Keyboard** | Swiss German | `keyboard: {layout, variant}` | `keyboard-configuration/xkb-keymap`, and `keymap=` on the kernel line | `keyboard --vckeymap --xlayouts` |
| **Time zone** | `Europe/Zurich` | `timezone` | `time/zone` (clock in UTC) | `timezone --utc` |

23 locales are in the list (others through the API), 20 keyboards, and
every time zone of the tz database.

## Host name

| Option | Default | Effect |
|---|---|---|
| **Host name prefix** | name of the distribution | Each PC gets `prefix-xxxxx` with a random suffix of 5 characters (`ubuntu-4k7qx`, `debian-…`, `linux-…` without a prefix). Lowercase letters, digits and dashes, up to 41 characters. |
| **Computer name: prefix and serial number** | off | After the install the host name becomes `prefix-serial` (or just the serial without a prefix): the PC's serial number from the firmware, letters and digits only, lowercase, at most 20 characters (the end is kept). `/etc/hostname` and `/etc/hosts` are changed. PCs without a serial keep the random name. Runs in `post.sh` (Ubuntu, Debian) or `%post` (RHEL family). |

## Account

| Option | Default | Ubuntu | Debian | RHEL family |
|---|---|---|---|---|
| **User name** | `localadmin` | `identity.username` (in group sudo) | `passwd/username` (in group sudo; root login disabled) | `user --groups=wheel`; `rootpw --lock` |
| **Password** | | `identity.password` | `passwd/user-password-crypted` | `user --iscrypted --password` |
| **SSH public keys** | | `ssh.authorized-keys`; password login over SSH is off when keys are set | written to `~/.ssh/authorized_keys` by `post.sh` | `sshkey --username` |

- The user name must be lowercase (letters, digits, `_`, `-`, up to 32) and
  not a system name like `root`, `admin` or `sudo`.
- The password is stored and served only as a SHA-512 crypt hash (`$6$`),
  which all three installers accept.
- Up to 20 SSH keys (ed25519, RSA, ECDSA, security keys), one per line.
- An SSH server is installed on all three.

## Disk

| Option | Default | Ubuntu | Debian | RHEL family |
|---|---|---|---|---|
| **Target disk: first disk** | yes | layout without `match` | `partman-auto` default | `clearpart --all --initlabel` (all disks) |
| **Target disk: largest disk (no USB)** | | `match: {size: largest}` | `partman/early_command` picks the largest non-USB disk | `%pre` script writes `ignoredisk --only-use` and `clearpart --drives` for that disk |
| **Layout: LVM** | yes | `layout: {name: lvm}` | `partman-auto/method lvm`, recipe `atomic`, full size | `autopart --type=lvm` |
| **Layout: plain partitions** | | `layout: {name: direct}` | `partman-auto/method regular`, recipe `atomic` | `autopart --type=plain` |
| **Encrypt the disk (LUKS)** | off | LVM on LUKS, `layout.password` | `partman-auto/method crypto`, `partman-crypto/passphrase` | `autopart --encrypted --luks-version=luks2 --passphrase` |

- The target disk is **wiped**.
- With encryption the layout is always LVM, and the PC asks for the
  passphrase at every boot: it does not start unattended any more. The
  passphrase has 8 to 127 characters, without quotes, `\`, `$` and
  backticks, and is stored in plain text in the profile and the answer
  file.
- "Largest disk" skips removable and USB disks, CD drives, loop, RAM,
  zram, device mapper and software RAID devices.

## Software

| Option | Default | Ubuntu | Debian | RHEL family |
|---|---|---|---|---|
| **Install type: minimal** | | `source: {id: ubuntu-server-minimal}` | tasks: `ssh-server` | `@^minimal-environment` |
| **Install type: server** | yes | the server ISO's default | tasks: `standard, ssh-server` | `@^minimal-environment`, `@standard` |
| **Install type: desktop** | | adds `ubuntu-desktop-minimal` | tasks: `standard, ssh-server, desktop, gnome-desktop` | `@^graphical-server-environment` |
| **Additional packages** | | `packages` | `pkgsel/include` | `%packages` (missing packages are ignored, for EPEL names) |
| **Package mirror** | distribution default | `apt.primary` (geoip off) | `mirror/http/hostname` and `directory` (default deb.debian.org) | not used: packages come from the ISO |
| **HTTP proxy** | | `proxy` | `mirror/http/proxy` | `proxy=` in `/etc/dnf/dnf.conf` (installed system) |

Up to 100 package names. Kickstart groups and environments work too
(`@development`, `@^server-product-environment`).

## System

| Option | Default | Ubuntu | Debian | RHEL family |
|---|---|---|---|---|
| **Install security updates automatically** | on | `updates: security`, package `unattended-upgrades` | `pkgsel/update-policy unattended-upgrades` | package `dnf-automatic`, set to apply security updates, timer enabled |
| **Time servers** | distribution default | `post.sh`: systemd-timesyncd drop-in, chrony sources if chrony is installed | same as Ubuntu | `timesource --ntp-server` |
| **Turn on the firewall (SSH stays open)** | off | `post.sh`: `ufw allow 22/tcp`, ufw enabled | package `ufw`, then as Ubuntu | `firewall --enabled --ssh` |
| **SELinux** | default (enforcing) | | | `selinux --enforcing` or `--permissive` |

Up to 5 time servers, as host names or IP addresses.

## After the install

| Option | Default | Effect |
|---|---|---|
| **Commands after the install** | | One command per line, run as root in the installed system, in `post.sh` (Ubuntu, Debian) or `%post` (RHEL family). The PC's serial number is `$1` in `post.sh`. Up to 200 commands, 64 KB. |
| **Report to easypxe when the install is finished** | on | the last command posts the host name to `/report`: `late-commands` (Ubuntu), `preseed/late_command` (Debian), `%post` (RHEL family) |

All three installers reboot into the installed system at the end.

## Expert: own answer files

**Own autoinstall**, **own preseed** and **own kickstart** each replace the
form for that installer only (up to 256 KB each). Placeholders:
<code v-pre>{{easypxe}}</code> (boot server URL) and <code v-pre>{{hostname}}</code>
(generated host name). The kernel arguments (Debian's locale, keymap and host
name) still come from the form.

## Profiles from before v0.3

Profiles saved before v0.3 have no disk layout and install type. They keep
their old behaviour until you save them again: plain partitions on Ubuntu
and Debian, Anaconda's default layout on the RHEL family, minimal
environment on kickstart. Saving a profile fills in the new defaults (LVM,
first disk, server).
