# Configuration

Only a few settings live in the environment: the ones easypxe needs before
the web UI runs. Everything else is set in the web UI and stored in the
database.

| Variable | Default | Meaning |
|---|---|---|
| `EASYPXE_ADMIN_PASSWORD` | (required) | password of the web UI account, at least 8 characters |
| `EASYPXE_ADMIN_PASSWORD_FILE` | | read the password from this file instead (Docker secrets) |
| `EASYPXE_ADMIN_USER` | `admin` | user name of the web UI account |
| `EASYPXE_UI_PORT` | `8443` | port of the web UI |
| `EASYPXE_BOOT_PORT` | `8080` | port of the boot HTTP server; must differ from the UI port |
| `EASYPXE_TFTP_PORT` | `69` | TFTP port (PXE firmware always uses 69: change it only behind a port forward) |
| `EASYPXE_DATA_DIR` | `/data` (container), `/var/lib/easypxe` (install script) | database, images, certificate, SMB state |
| `EASYPXE_INTERFACE` | interface with the default route | first start only; then set on the Network page |
| `EASYPXE_SERVER_IP` | first IPv4 of the interface | first start only; then set on the Network page |
| `EASYPXE_TLS` | `on` | `off` serves the web UI over plain HTTP, for a reverse proxy that terminates TLS |
| `EASYPXE_TLS_CERT`, `EASYPXE_TLS_KEY` | self-signed | your own certificate and key (PEM); set both or neither |
| `EASYPXE_UPDATE_CHECK` | `on` | `off`: do not ask GitHub for new releases |

easypxe refuses to start with an invalid value and says which one.

## Where to set them

- **Install script:** `/etc/easypxe/easypxe.env`, then
  `systemctl restart easypxe`.
- **Docker:** `environment:` in the compose file, then
  `docker compose up -d`.

## The self-signed certificate

Without `EASYPXE_TLS_CERT`, easypxe creates a self-signed certificate in
`<data>/tls/` (for the server's host name and IP address) and renews it
when it expires within 30 days. Browsers warn once.
To use your own, point the two variables to PEM files readable by easypxe.

## Settings in the web UI

| Page | Settings |
|---|---|
| Network | interface, advertised server IP, DHCP mode, full DHCP range and options, UEFI boot loader, Secure Boot |
| Boot menu | title, timeout, default entry, entries, boot rules, boot from disk after an install |
| Profiles | Windows and Linux profiles |
| Images | imported images and their names |

The web UI has English and German. It starts in the browser's language
(German for `de`, else English) and can be switched with EN / DE in the
header.

## The web UI account

There is one account, from the environment. Change the password in the
environment and restart easypxe. Sessions last 12 hours. After 10 failed
sign-ins within 15 minutes, an IP address has to wait.
