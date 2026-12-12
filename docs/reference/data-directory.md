# Data directory

Everything easypxe keeps is in one directory: `/data` in the container,
`/var/lib/easypxe` with the install script (`EASYPXE_DATA_DIR`).

```text
<data>/
├── easypxe.db          SQLite database (with -wal and -shm files)
├── images/             imported images, one folder per image; the SMB share
│   ├── 3f2a9c1d/       a Windows image: the content of the ISO
│   ├── 7b01e4aa/       an Ubuntu image: image.iso, casper/vmlinuz, casper/initrd, EFI/BOOT/BOOTX64.EFI
│   └── .tmp-…/         imports in progress (removed at startup)
├── import/             drop ISOs here to import them
├── uploads/            uploads in progress (private, cleaned after 24 hours)
├── smb/                easypxe's own smbd: smb.conf, passwords, state (private)
└── tls/                the self-signed certificate (cert.pem, key.pem)
```

## The database

`easypxe.db` (SQLite) holds:

| Table | Content | Kept |
|---|---|---|
| `kv` | settings (network, menu, rules), profiles, image list, SMB password, boot clients | |
| `events` | the event log | last 5'000 |
| `leases` | full DHCP leases | until they expire or are deleted |
| `installs` | install history | last 10'000 |
| `installed` | installed PCs (MAC, time, name, entry) | up to 20'000 |

The database and its files are readable by root only (`0600`). The data
directory itself is `0711`, so that the SMB share can reach `images/`
without listing the rest.

## Backing up the whole directory

The web UI backup has settings, menu and profiles. To keep everything
(images, history, installed PCs, logs), stop easypxe and copy the
directory:

```sh
systemctl stop easypxe
tar -C /var/lib -czf easypxe-data.tar.gz easypxe
systemctl start easypxe
```

Restoring it on another server and starting the same or a newer easypxe
version brings everything back. Check the **Network** page afterwards.

## Disk space

Windows images take about the size of their ISO (5 to 7 GB), RHEL DVD
images about 10 GB, Ubuntu the ISO plus a few MB. The dashboard warns below
5 GB free. Delete images you no longer use on the **Images** page; deleting
files in `images/` by hand leaves broken entries in the image list.
