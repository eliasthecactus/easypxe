# DHCP modes

A PC that boots from the network needs two things from DHCP: an IP address,
and where to load its boot loader. easypxe can provide the second part next
to your DHCP server, both parts, or neither.

| Mode | Use it when | Addresses from | Boot information from |
|---|---|---|---|
| **proxyDHCP** (default) | a DHCP server already runs (router, firewall, Windows Server) | your DHCP server | easypxe |
| **Full DHCP** | isolated network or lab without a DHCP server | easypxe | easypxe |
| **Off** | you want to configure everything on your DHCP server, or easypxe is in another network | your DHCP server | your DHCP server (options 66/67) |

## proxyDHCP

proxyDHCP is part of the PXE specification. The PC broadcasts its
DHCPDISCOVER; both DHCP servers see it. Your server offers an address,
easypxe offers only the boot information. The PC combines both.

```mermaid
sequenceDiagram
  participant PC
  participant DHCP as Your DHCP server
  participant E as easypxe
  PC->>DHCP: DISCOVER (broadcast, PXEClient)
  PC->>E: (same broadcast)
  DHCP-->>PC: OFFER: address, gateway, DNS
  E-->>PC: OFFER: no address, next server + boot file
  PC->>DHCP: REQUEST address
  DHCP-->>PC: ACK
  Note over PC: loads the boot file from easypxe
```

- Nothing changes on your DHCP server, and PCs that do not boot from the
  network never see easypxe.
- easypxe has to receive the broadcast: it must be in the same layer 2
  network, or your DHCP relay (IP helper) must forward to easypxe too. A
  relayed request is answered back to the relay.
- Firmware that follows the PXE specification closely asks easypxe again
  on UDP 4011; easypxe answers there as well.
- If your DHCP server itself sends options 66/67 or has a PXE service (WDS),
  PCs get two boot offers. Which one wins depends on the firmware. The
  dashboard warns about this: turn PXE off on the other server.

## Full DHCP

easypxe is the DHCP server. Set on the **Network** page:

| Setting | Notes |
|---|---|
| Range start, range end | in the subnet of the interface, at most 65'536 addresses |
| Netmask | between /8 and /30 |
| Gateway | optional |
| DNS servers | up to 3, optional |
| Domain name | optional |
| Lease time | 5 minutes to 7 days |

- easypxe never hands out its own address or the gateway's.
- Leases are stored, so PCs keep their address across restarts. The
  **Network** page lists them, and you can delete one.
- Every client gets an address; boot clients also get the boot fields.
- Relayed requests are ignored: full mode serves only the subnet easypxe is
  in.

::: danger Only on networks without another DHCP server
Two DHCP servers in one network hand out conflicting addresses. easypxe
asks for confirmation when you switch to full mode, and the dashboard shows
an error when it sees another DHCP server.
:::

## Off

easypxe sends no DHCP at all. Configure your DHCP server with the values the
**Network** page shows under **Values for your DHCP server**:

| Client | Next server (option 66) | Boot file (option 67) |
|---|---|---|
| BIOS (option 93 = 0) | `10.0.0.5` | `undionly.kpxe` |
| UEFI x64 (option 93 = 7 or 9) | `10.0.0.5` | `ipxe.efi` |
| UEFI ARM64 (option 93 = 11) | `10.0.0.5` | `arm64/ipxe.efi` |
| UEFI HTTP boot x64 (option 93 = 16) | `10.0.0.5` | `http://10.0.0.5:8080/ipxe.efi` |
| iPXE (user class "iPXE") | `10.0.0.5` | `http://10.0.0.5:8080/boot.ipxe` |

(With Secure Boot or snponly.efi on, the file names change; the page shows
the current values.)

The last row matters. The loaders are the iPXE project's standard builds
without an embedded script: iPXE asks DHCP again and loads whatever file it
gets. If that is `ipxe.efi` again, it loops. So your DHCP server has to tell
iPXE apart from the firmware: on Windows Server DHCP with a policy on the
user class `iPXE`, on ISC dhcpd or Kea with a class that tests option 77,
on dnsmasq with `dhcp-userclass`. If your DHCP server cannot do that, use
proxyDHCP.

## The network scan

To check the mode against reality, easypxe sends two DHCPDISCOVERs from its
interface (with its own MAC, because switches with DHCP snooping drop
others): a normal one and one that looks like a BIOS PXE client. It collects
the offers for a few seconds and repeats once for slow servers. For each
server it notes whether it offers addresses, whether it answers boot
clients, and which boot file and next server it names.

The scan runs after every network change, every 15 minutes, and on
**Scan network**. Its results are the **Checks** on the dashboard.

## Interface and server IP

- **Interface**: Automatic picks the interface with the default route.
- **Advertised server IP**: the address PCs use for TFTP, HTTP and SMB.
  Empty means the first IPv4 address of the interface. Set it if the
  interface has several addresses.

A change on the Network page applies immediately: DHCP restarts on the new
interface, and the boot URL in all menus and answer files follows.
