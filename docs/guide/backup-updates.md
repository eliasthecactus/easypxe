# Backup and updates

## Backup

**System** → **Download backup** saves one JSON file with:

- the network settings,
- the boot menu with its rules,
- all profiles,
- the list of images (name, kind, version and editions; not the files).

::: warning The backup contains passwords
Profiles hold the Windows administrator password, Wi-Fi passwords and LUKS
passphrases in plain text, and Linux password hashes. Keep the file safe.
:::

Images are not part of the backup: they are large and can be imported
again from their ISOs.

## Restore

**System** → **Import a backup**:

1. Choose the **Backup file** and the parts to take over: **Network
   settings**, **Boot menu**, **Profiles**. Take the network settings only
   on the same network: the interface and addresses come along.
2. **Check** shows what would happen, without changing anything: the
   version and date of the backup, how many profiles and menu entries it
   takes over, and which entries it leaves out and why.
3. **Import** applies it.

How menu entries find their images on the new server:

- by ID, if the image is the same (restore on the same server),
- else by **kind and name** (case does not matter), so import the images
  on the new server first and give them the same names,
- Windows editions by their name ("Windows 11 Pro"), since the index can
  differ between ISOs.

Entries whose image, edition or profile is missing are listed and left out.
If the default entry was left out, **Boot from local disk** becomes the
default. Profiles with the same ID are replaced.

A backup from a newer easypxe can be imported; settings this version does
not know are left out, and easypxe says so. Backups from before v0.3 have
no `localAfterInstall` setting: easypxe turns it on, as for new
installations.

### Moving to a new server

1. Install easypxe on the new server.
2. Import the same ISOs on the **Images** page, with the same names.
3. Import the backup.
4. Check the **Network** page: the interface and IP of the old server may
   not exist on the new one.

The list of installed PCs, the install history and the logs stay on the
old server. To keep them, copy the whole data directory instead (with
easypxe stopped).

## Updates

easypxe asks GitHub once a day for the latest release and shows a hint on
the **System** page when there is a newer one. It never installs anything
by itself. The first check runs a minute after the start; **Check now**
asks right away. Turn the check off with
`EASYPXE_UPDATE_CHECK=off`.

To update:

- **Install script:** run the install command again.

  ```sh
  curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh
  ```

- **Docker:**

  ```sh
  docker compose pull && docker compose up -d
  ```

Settings, profiles, images and the list of installed PCs stay. Release
notes: [GitHub releases](https://github.com/eliasthecactus/easypxe/releases).

::: warning Do not update during installs
A restart breaks installs that are copying files from easypxe at that
moment: Windows Setup over SMB, the RHEL family over HTTP. Click
**Reinstall** for those PCs and boot them again. Installs that are past the
copy step (Windows after its first restart) are not affected.
:::
