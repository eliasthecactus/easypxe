# Boot server URLs

The boot HTTP server (port 8080) is what iPXE, the installers and the
installed systems talk to. It needs no login, as network boot requires, and
it serves only these paths. It never serves the admin API.

Examples use `http://10.0.0.5:8080`.

## Menu

| Path | Method | Returns |
|---|---|---|
| `/boot.ipxe` | GET | without parameters: the [stub](/how-it-works/boot-flow#_4-the-stub); with `mac` or `platform`: the menu for that PC |
| `/hello?mac=…&entry=…` | GET | records a menu choice; called by the menu |
| `/healthz` | GET | `204`, for the container health check (not logged) |

`/boot.ipxe` parameters (iPXE fills them in):

| Parameter | iPXE setting | Used for |
|---|---|---|
| `mac` | `${netX/mac}` | rules, installed PCs, dashboard |
| `platform` | `${platform}` (`pcbios`, `efi`) | rule **Firmware** |
| `arch` | `${buildarch}` (`i386`, `x86_64`, `arm64`) | rule **Architecture** |
| `uuid` | `${uuid}` | rule **System UUID** |
| `serial` | `${serial:uristring}` | rule **Serial number**, dashboard |
| `manufacturer` | `${manufacturer:uristring}` | rule **Manufacturer**, dashboard |
| `product` | `${product:uristring}` | rule **Model**, dashboard |
| `asset` | `${asset:uristring}` | rule **Asset tag** |

You can try a decision with curl:

```sh
curl 'http://10.0.0.5:8080/boot.ipxe?mac=52:54:00:12:34:56&platform=efi&arch=x86_64&manufacturer=HP&product=HP%20EliteBook%20840%20G9'
```

(This records the request on the dashboard like a real PC.)

## Loaders

| Path | File |
|---|---|
| `/undionly.kpxe` | iPXE for BIOS |
| `/ipxe.efi`, `/snponly.efi` | iPXE for UEFI x64 |
| `/arm64/ipxe.efi`, `/arm64/snponly.efi` | iPXE for UEFI ARM64 |
| `/sb/ipxe-shim.efi`, `/sb/snponly-shim.efi` | Microsoft-signed shim (x64), loads the signed iPXE next to it |
| `/sb/ipxe.efi`, `/sb/snponly.efi` | signed iPXE (x64) |
| `/arm64/sb/…` | the same for ARM64 |
| `/wimboot` | wimboot |

The same files are served over TFTP, under the same paths.

## Images

| Path | Returns |
|---|---|
| `/img/<image>/<path>` | a file of an extracted image, for example `/img/3f2a9c1d/sources/boot.wim` or `/img/3f2a9c1d/casper/vmlinuz`; supports range requests |
| `/iso/<image>.iso` | the kept ISO of an Ubuntu image or a plain ISO |

Only images that are ready are served. The kept `image.iso` is not
reachable under `/img/`.

## Generated files

`<entry>` is the ID of a menu entry with an image. The files exist only for
enabled entries whose image and profile fit.

| Path | For | Content |
|---|---|---|
| `/w/winpeshl.ini` | Windows | runs `install.cmd` in Windows PE |
| `/w/<entry>/install.cmd` | Windows | network, share, Setup (contains the share password) |
| `/w/<entry>/unattend.xml?fw=efi&serial=…` | Windows with a profile | the answer file; `fw=pcbios` for the BIOS layout |
| `/l/<entry>/user-data` | Ubuntu with a profile | autoinstall |
| `/l/<entry>/meta-data` | Ubuntu with a profile | cloud-init meta-data (instance ID, host name) |
| `/l/<entry>/vendor-data` | Ubuntu with a profile | empty |
| `/l/<entry>/preseed.cfg` | Debian with a profile | preseed |
| `/l/<entry>/ks.cfg` | RHEL family with a profile | kickstart |
| `/l/<entry>/post.sh` | Linux with a profile | the post-install script |

These are generated on every request and never cached.

## Report

```http
POST /report?os=windows
Content-Type: text/plain

PC-5CG1234XYZ
```

Tells easypxe that the install on the calling PC finished. The body is the
computer name (up to 80 characters are kept), `os` is a short label. The
answer is `204`. easypxe links the report to a PC by the caller's IP (see
[decisions](/how-it-works/decisions#after-the-install)). At most 10 reports
per minute per IP address.

To report from your own answer file or from a task sequence:

::: code-group

```powershell [Windows]
Invoke-WebRequest -UseBasicParsing -Method POST -Uri 'http://10.0.0.5:8080/report?os=windows' -Body $env:COMPUTERNAME
```

```sh [Linux]
curl -fsS -X POST --data "$(cat /etc/hostname)" 'http://10.0.0.5:8080/report?os=linux'
```

:::
