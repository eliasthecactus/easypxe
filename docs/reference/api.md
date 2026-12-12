# Admin API

The web UI is a client of a JSON API on the UI port (8443). You can use the
same API from scripts. It is not versioned separately: it follows the
easypxe release, and fields can be added in any version.

## Authentication

1. Sign in:

   ```sh
   curl -k -c jar -H 'X-Easypxe: 1' -H 'Content-Type: application/json' \
     -d '{"username":"admin","password":"…"}' https://10.0.0.5:8443/api/login
   ```

   The answer sets the session cookie `easypxe_session` (12 hours,
   `HttpOnly`, `SameSite=Strict`, `Secure` with TLS).

2. Send the cookie with every request. **Every request that changes
   something** (POST, PUT, PATCH, DELETE), the login included, needs the
   header `X-Easypxe` with any value. Browsers do not send custom headers
   across sites without a CORS preflight, which easypxe never allows, so
   this blocks cross-site request forgery.

   ```sh
   curl -k -b jar https://10.0.0.5:8443/api/status
   curl -k -b jar -H 'X-Easypxe: 1' -X DELETE https://10.0.0.5:8443/api/installed/52:54:00:12:34:56
   ```

Errors are JSON: `{"error": "…"}`, for validation errors with `"field"`
naming the input (for example `entries.2.profileId`). Status codes: `400`
invalid input, `401` not signed in, `403` missing header, `404` not found,
`409` conflict (an image or profile still in use), `429` too many sign-in
attempts.

## Endpoints

### Session

| Method and path | Does |
|---|---|
| `POST /api/login` | sign in: `{"username", "password"}` |
| `POST /api/logout` | sign out |
| `GET /api/session` | whether the cookie is valid, and the user name |

### Status and network

| Method and path | Does |
|---|---|
| `GET /api/status` | services, network, checks, scan result, boot clients, versions, update state: everything the dashboard shows |
| `GET /api/interfaces` | network interfaces and their IPv4 addresses |
| `POST /api/network/scan` | run the [network scan](/how-it-works/network-modes#the-network-scan) now and return its result |
| `GET /api/dhcp/values` | the option 66/67 values for mode Off |
| `GET /api/leases` | full DHCP leases |
| `DELETE /api/leases/{mac}` | delete a lease |
| `GET /api/clients` | boot clients (the dashboard list) |

### Settings

| Method and path | Does |
|---|---|
| `GET /api/settings` | network and menu settings |
| `PUT /api/settings/network` | replace the network settings |
| `PUT /api/settings/menu` | replace the menu: title, timeout, default, entries, rules, `localAfterInstall`. Missing `rules` or `localAfterInstall` keep their current values; unknown fields are refused. |
| `POST /api/menu/preview` | render the iPXE menu script for a (not yet saved) menu |

### Rules and installed PCs

| Method and path | Does |
|---|---|
| `POST /api/rules/test` | `{"menu": {…}, "client": {"mac", "ip", "firmware", "arch", "manufacturer", "product", "serial", "uuid", "asset"}}`: what that PC would get. Returns `action`, `entryId`, `entryLabel`, `reason` (`installed`, `pending`, `rule` or empty) and `rule`. |
| `GET /api/installed` | the installed PCs, and whether boot from disk after an install is on |
| `DELETE /api/installed/{mac}` | Reinstall one PC |
| `DELETE /api/installed/all` | Reinstall all |

### Images

| Method and path | Does |
|---|---|
| `GET /api/images` | images, files in the import folder, whether 7-Zip is there |
| `POST /api/images` | start an import: `{"source": "url", "url"}`, `{"source": "folder", "file"}`, `{"source": "upload", "upload"}` or `{"source": "debian", "release": "trixie"}`; optional `"name"` |
| `PATCH /api/images/{id}` | rename: `{"name"}` |
| `DELETE /api/images/{id}` | delete, or cancel the import (`409` while a menu entry uses it) |
| `POST /api/uploads` | start an upload: `{"name", "size"}`; returns the upload ID |
| `GET /api/uploads/{id}` | bytes received so far (to resume) |
| `PUT /api/uploads/{id}?offset=N` | append a chunk at offset N (up to 128 MB per request); `409` with the current size if the offset is wrong |
| `DELETE /api/uploads/{id}` | cancel an upload |

Uploading a large ISO from a script:

```sh
id=$(curl -sk -b jar -H 'X-Easypxe: 1' -H 'Content-Type: application/json' \
  -d "{\"name\":\"win11.iso\",\"size\":$(stat -c %s win11.iso)}" \
  https://10.0.0.5:8443/api/uploads | jq -r .id)
# send in 64 MB chunks
split -b 64M -d win11.iso part. && off=0
for p in part.*; do
  curl -sk -b jar -H 'X-Easypxe: 1' -X PUT --data-binary @"$p" \
    "https://10.0.0.5:8443/api/uploads/$id?offset=$off" >/dev/null
  off=$((off + $(stat -c %s "$p")))
done
curl -sk -b jar -H 'X-Easypxe: 1' -H 'Content-Type: application/json' \
  -d "{\"source\":\"upload\",\"upload\":\"$id\"}" https://10.0.0.5:8443/api/images
```

(Copying the ISO into the import folder is simpler when you have shell
access to the server.)

### Profiles

| Method and path | Does |
|---|---|
| `GET /api/profiles` | profiles, plus the lists the form offers (`windowsLists`, `keyboards`, `linuxLocales`, `linuxTimeZones`) |
| `POST /api/profiles` | create a profile |
| `PUT /api/profiles/{id}` | replace a profile |
| `DELETE /api/profiles/{id}` | delete (`409` while a menu entry uses it) |
| `POST /api/profiles/preview` | render an answer file: `{"profile", "format", "imageId", "edition"}`; `format` is `uefi` or `bios` for Windows, `autoinstall`, `preseed` or `kickstart` for Linux |

The profile JSON has the fields of the
[Windows](/reference/windows-profile) and [Linux](/reference/linux-profile)
references; `GET /api/profiles` shows their exact names.

### Logs, history, backup, updates

| Method and path | Does |
|---|---|
| `GET /api/events?limit=200&kind=dhcp` | the event log, newest first (up to 1'000) |
| `GET /api/events/stream` | the event log live, as server-sent events |
| `GET /api/installs` | install history; `?format=csv` as a CSV file |
| `GET /api/backup` | download a backup |
| `POST /api/backup/import` | `{"backup": {…}, "network", "menu", "profiles", "dryRun"}` (booleans); returns what was or would be taken over |
| `POST /api/update/check` | ask GitHub for the latest release now |
