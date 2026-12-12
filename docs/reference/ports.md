# Ports and firewall

| Port | Protocol | Service | Who connects | Login |
|---|---|---|---|---|
| 67 | UDP | DHCP (proxyDHCP and full mode) | PCs (broadcast), DHCP relays | |
| 4011 | UDP | proxyDHCP for UEFI and strict PXE clients | PCs | |
| 69 | UDP | TFTP, the boot loaders | PC firmware | |
| 8080 | TCP | boot HTTP: menu, kernels, images, answer files, reports | iPXE, installers, installed systems | none |
| 445 | TCP | SMB share for Windows Setup | Windows PE | share password |
| 8443 | TCP | web UI and API (HTTPS) | admins | yes |

- In mode **Off**, easypxe does not listen on 67 and 4011.
- `EASYPXE_UI_PORT` and `EASYPXE_BOOT_PORT` move the two HTTP ports. The
  others are fixed by the protocols PCs use.
- easypxe also sends DHCP discovers from port 68 for the
  [network scan](/how-it-works/network-modes#the-network-scan).

## When a port is taken

easypxe checks every port at startup. If another program holds one, the
dashboard and the log name it, for example `TCP port 445 is used by smbd
(pid 812)`. easypxe keeps trying and starts the service once the port is
free. Usual suspects:

| Port | Often held by |
|---|---|
| 67 | dnsmasq (libvirt, LXD, Pi-hole), isc-dhcp-server, Kea |
| 69 | tftpd-hpa, dnsmasq with TFTP |
| 445 | the distribution's Samba (`smbd`) |
| 8080, 8443 | other web applications |

## Host firewall

The PCs need to reach the boot ports; the admins need 8443.

**ufw (Debian, Ubuntu):**

```sh
ufw allow 67/udp
ufw allow 69/udp
ufw allow 4011/udp
ufw allow 8080/tcp
ufw allow 445/tcp
ufw allow 8443/tcp
```

**firewalld (RHEL family):**

```sh
firewall-cmd --permanent --add-service=dhcp --add-service=tftp --add-service=samba
firewall-cmd --permanent --add-port=4011/udp --add-port=8080/tcp --add-port=8443/tcp
firewall-cmd --reload
```

TFTP sends the file from a new, random UDP port. Stateful firewalls need
their TFTP helper (firewalld's `tftp` service has it) or have to allow the
reply traffic; otherwise the PC requests the file and never gets it.

## Between networks

If PCs and easypxe are in different networks (with a DHCP relay or options
66/67), the routers and firewalls between them have to pass UDP 69 and TCP
8080 and 445 from the PCs to easypxe, and the installed systems have to
reach TCP 8080 for the "install finished" report.
