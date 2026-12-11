# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems. Use GitHub's
private reporting instead: **Security** tab → **Report a vulnerability**
(https://github.com/eliasthecactus/easypxe/security/advisories/new).

Include the easypxe version, how it is installed (container or install
script) and the steps to reproduce. You get an answer within a week. Fixes
are released as a new version and described in a security advisory.

Only the latest release gets security fixes.

## What easypxe sends out

Once a day easypxe asks `api.github.com` for the latest release (for the
update hint in the UI). Nothing else is sent. Turn it off with
`EASYPXE_UPDATE_CHECK=off`.

## What easypxe protects, and what it cannot

- The web UI and its API need a login. Sign-in attempts are rate limited,
  and changes need a CSRF header.
- The boot port (8080), TFTP and DHCP work without a login, as network
  boot requires. They serve boot files and answer files, never the admin
  API. Answer files can contain installation passwords: run easypxe on a
  network you trust and change those passwords after the install.
- The SMB share is read only, with its own random password.

## Verifying releases

Release files are listed with their SHA-256 in `SHA256SUMS`, and the
install script checks them. Container images on ghcr.io are signed with
cosign (keyless, GitHub Actions):

```sh
cosign verify ghcr.io/eliasthecactus/easypxe:latest \
  --certificate-identity-regexp '^https://github.com/eliasthecactus/easypxe/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```
