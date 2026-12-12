# First steps

From an empty server to the first unattended install. It takes as long as
the ISO import, the rest is a few minutes.

## 1. Sign in

Open `https://<server>:8443` and sign in as `admin` with the password from
the install script or from `EASYPXE_ADMIN_PASSWORD`. The certificate is
self-signed, so the browser asks once. Use your own certificate with
`EASYPXE_TLS_CERT` and `EASYPXE_TLS_KEY`.

## 2. Check the network

Open **Network**:

- **Interface** and **Advertised server IP**: the network easypxe serves
  and the address PCs use to reach it. Automatic is right in most cases.
- **DHCP mode**: keep **proxyDHCP** if a DHCP server already runs in the
  network (router, Windows Server). Use **Full DHCP** only for an isolated
  network without one. Use **Off** if you prefer to set options 66 and 67
  on your DHCP server. [Which mode?](/how-it-works/network-modes)
- **Secure Boot**: turn it on if your PCs boot with Secure Boot on. It does
  not hurt PCs with Secure Boot off. [Details](/how-it-works/secure-boot)

Then look at the **Dashboard**. Under **Checks**, easypxe reports whether
a DHCP server answered and whether it fits the mode, whether another boot
server answers PXE clients, and whether any port is blocked.

## 3. Import an image

Open **Images** and choose one of four ways:

| Tab | Use it for |
|---|---|
| Upload | an ISO on your computer; a broken upload resumes when you choose the same file again |
| From URL | easypxe downloads the ISO itself |
| Import folder | large files or scripts: copy ISOs into `<data>/import` on the server and pick them from the list |
| Debian netboot | Debian 12 or 13: easypxe fetches the official netboot files |

easypxe detects what the ISO is and prepares it. A Windows ISO is
extracted and its editions are read; that takes a few minutes. More in
[Images](./images).

## 4. Create a profile

Open **Profiles** and click **New Windows profile** or **New Linux
profile**. The defaults give a working install; set at least:

- the local administrator (Windows) or user (Linux) and its password,
- language, locale, keyboard and time zone.

The **Preview** shows the answer file the profile produces. More in
[Profiles](./profiles).

::: warning Passwords in answer files
PXE clients load answer files without a login, so anyone in this network
can read them. Use a temporary password for the install and change it
afterwards (or let your management tool do it).
:::

## 5. Add a menu entry

On **Images**, click **Add to the boot menu** next to the image, or open
**Boot menu** and add an entry of type **Install from image**:

- **Image**, and for Windows the **Edition**,
- **Profile**: your profile, or **None (manual setup)** for the normal
  installer with all its questions.

Keep **Boot from local disk** as the default entry. Then a PC that boots
from the network by accident starts its own system after the timeout.

## 6. Boot a PC

Set the PC to boot from the network (often F12 at power on, or "PXE" /
"Network" / "IPv4" in the boot menu of the firmware). The PC gets the menu:

![Boot menu page](../screenshots/menu.png)

Pick your entry. On the dashboard the PC moves through the steps **DHCP**,
**Loader**, **In the menu**, **Starting**, **Installing** and **Finished**.

With **Boot from disk after a successful install** on (the default), the
PC boots from its disk during the restarts of the install and afterwards.
Click **Reinstall** on the dashboard or the Boot menu page to give it the
menu again.

## Next steps

- [Boot rules](./boot-rules): start installs on certain PCs without anyone
  at the keyboard.
- [Troubleshooting](./troubleshooting) if a PC does not get the menu.
