# Install

## Requirements

- A **Linux host** in the network you want to install PCs in: a VM or a
  small box is enough. easypxe answers DHCP broadcasts, so it has to be in
  the same layer 2 network (VLAN) as the PCs, or reachable through a DHCP
  relay ([see below](#more-than-one-network)).
- About **10 GB free per Windows image** (the ISO is extracted), plus the
  size of each Linux ISO. The dashboard warns below 5 GB free.
- **Samba** (`smbd`) for Windows installs and **7-Zip** for ISO imports.
  The container image has both; the install script installs them.
- Free ports 67, 69 and 4011 (UDP), 445, 8080 and 8443 (TCP). See
  [Ports and firewall](/reference/ports).

easypxe runs as root (or in a container with `NET_ADMIN`, `NET_RAW` and
`NET_BIND_SERVICE`): DHCP and TFTP need privileged ports and raw broadcasts,
and it starts its own `smbd`.

## Option 1: install script (systemd)

```sh
curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh
```

The script:

1. installs Samba, 7-Zip, curl and the CA certificates from your
   distribution (apt, dnf or zypper),
2. downloads the release tarball for your architecture (amd64 or arm64) and
   checks it against `SHA256SUMS`,
3. puts the binary in `/usr/local/bin/easypxe`,
4. writes `/etc/easypxe/easypxe.env` with a generated admin password (only
   the first time),
5. creates and starts the systemd service `easypxe`,
6. prints the address of the web UI and the password.

| What | Where |
|---|---|
| Binary | `/usr/local/bin/easypxe` |
| Settings (environment) | `/etc/easypxe/easypxe.env` |
| Data: database, images, certificate | `/var/lib/easypxe` |
| Service | `systemctl status easypxe`, logs with `journalctl -u easypxe` |

Tested on Debian 13, Ubuntu 24.04 and AlmaLinux 9. On the RHEL family,
enable EPEL first so that 7-Zip can be installed.

**Update:** run the same command again. Settings and images stay.

**Uninstall:**

```sh
curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh -s -- --uninstall
```

This keeps `/etc/easypxe` and `/var/lib/easypxe`. Add `--purge` to delete
them too.

::: tip The distribution's own Samba
The script installs Samba but easypxe runs its own `smbd` with its own
configuration in the data directory. If the distribution's `smbd` service
already holds port 445, easypxe tells you on the dashboard. Stop it with
`systemctl disable --now smbd` if you do not need it.
:::

## Option 2: Docker

```yaml
services:
  easypxe:
    image: ghcr.io/eliasthecactus/easypxe:latest
    container_name: easypxe
    network_mode: host            # required for DHCP and TFTP broadcasts
    cap_add: [NET_ADMIN, NET_RAW, NET_BIND_SERVICE]
    environment:
      EASYPXE_ADMIN_PASSWORD: change-me-please   # at least 8 characters
    volumes:
      - ./data:/data
    restart: unless-stopped
```

```sh
docker compose up -d
```

- **Host networking is required.** DHCP and TFTP need broadcasts on the
  LAN, which a bridged container network does not pass. That also means a
  Linux host: Docker Desktop on macOS or Windows cannot serve DHCP to your
  LAN.
- Images exist for amd64 and arm64. Tags: `latest`, `0.3`, `0.3.0`.
- Everything easypxe keeps is in `/data` (see
  [Data directory](/reference/data-directory)).
- Instead of the password in the file you can mount a secret and set
  `EASYPXE_ADMIN_PASSWORD_FILE`.

**Update:**

```sh
docker compose pull && docker compose up -d
```

### Verify the image

Images are signed with cosign (keyless, from the release workflow) and come
with an SBOM and provenance:

```sh
cosign verify ghcr.io/eliasthecactus/easypxe:latest \
  --certificate-identity-regexp '^https://github.com/eliasthecactus/easypxe/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Choose the interface and address

At the first start easypxe takes the interface with the default route and
its first IPv4 address. Set `EASYPXE_INTERFACE` and `EASYPXE_SERVER_IP` to
start with others; after the first start both are set on the **Network**
page. See [Configuration](/reference/configuration) for every variable.

## More than one network

In **proxyDHCP** mode easypxe has to see the DHCP broadcast of a PC, so it
serves the network it is in. For PCs in other VLANs you have two choices:

- Add the easypxe server to your DHCP relay (IP helper) of that VLAN, next
  to your DHCP server. The relay forwards the broadcast to easypxe as well.
- Or set mode **Off** and enter options 66 and 67 on the DHCP server of
  that VLAN (the Network page shows the values).

**Full DHCP** mode serves only the subnet easypxe is in and ignores relayed
requests. See [DHCP modes](/how-it-works/network-modes).

## Next

[First steps](./first-steps): sign in, check the network, and install the
first PC.
