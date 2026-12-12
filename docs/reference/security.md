# Security

Network boot is built on protocols without authentication: DHCP, TFTP and
plain HTTP. Any PXE server, easypxe included, has to serve its boot files
and answer files to anyone in the network who asks. This page says what
easypxe protects, what it cannot, and how to run it safely.

## What is protected

- **Web UI and API**: one account from the environment. Sessions are random
  tokens in an `HttpOnly`, `SameSite=Strict` cookie (`Secure` with TLS),
  valid for 12 hours. After 10 failed sign-ins in 15 minutes an IP address
  has to wait. Every change needs the `X-Easypxe` header (CSRF
  protection). HTTPS by default.
- **Boot port**: serves only boot files, images and generated answer files.
  It never serves the admin API or the database, and paths cannot leave
  the image folders.
- **SMB share**: read only, its own user with a random password, no guest
  access, SMB 2.1 or newer, kept ISOs hidden.
- **Reports**: at most 10 per minute per IP, 512 bytes; a report can only
  mark a PC as installed.
- **Linux passwords** are stored and served as SHA-512 crypt hashes.
- **CSV export** escapes values that a spreadsheet would run as formulas.
- **Release files** are listed in `SHA256SUMS`, and the install script
  checks them. Container images are signed with cosign and come with an
  SBOM and provenance.

## What cannot be protected

- **Answer files are readable without a login** on the boot port. They
  contain the Windows administrator password, the Wi-Fi password and the
  LUKS passphrase in plain text, and the Linux password hash. Anyone in the
  network who can guess a menu entry ID can fetch them.
- **The SMB share password** is in `install.cmd`, also on the boot port.
  It gives read access to the Windows images.
- **DHCP and TFTP** can be answered by anyone. A rogue server in the same
  network can send PCs elsewhere. easypxe's network scan shows other boot
  servers, but it cannot stop them.
- **Boot rules and decisions** trust what a PC reports (MAC, serial,
  model). A PC can claim any value.

## Running easypxe safely

- Use a **deployment network**: a VLAN or a network you trust, not a guest
  or public network.
- Use **temporary passwords** in profiles and change them after the
  install, for example with your management tool (Intune, GPO, LAPS,
  Ansible).
- Keep **Boot from local disk** as the default entry, so a PC that boots
  from the network by accident does not install.
- Be careful with rules that **start an install right away**: every PC they
  match is wiped. Match narrowly (model and MAC prefix, or a subnet).
- Restrict the **web UI** (port 8443) to admin networks with a firewall,
  and use your own certificate.
- Keep the **backup file** safe: it contains the profile passwords.

## What easypxe sends out

Once a day easypxe asks `api.github.com` for the latest release, for the
update hint. Nothing else is sent. Turn it off with
`EASYPXE_UPDATE_CHECK=off`. Images come only from where you point easypxe
(a URL you enter, or deb.debian.org for Debian netboot).

## Reporting a vulnerability

See the [security policy](https://github.com/eliasthecactus/easypxe/blob/main/SECURITY.md).
Please do not open a public issue for security problems.
