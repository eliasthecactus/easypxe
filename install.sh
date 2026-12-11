#!/bin/sh
# easypxe installer for Linux hosts with systemd.
#
#   curl -fsSL https://github.com/eliasthecactus/easypxe/releases/latest/download/install.sh | sudo sh
#
# Run it again to update; your settings and images are kept.
#
# Options:
#   --version vX.Y.Z   install this release instead of the latest
#   --binary PATH      install a local easypxe binary (no download)
#   --no-deps          do not install Samba and 7-Zip
#   --uninstall        remove easypxe, keep settings and images
#   --purge            with --uninstall: also delete settings, images and the easypxe user
set -eu

REPO="eliasthecactus/easypxe"
BIN=/usr/local/bin/easypxe
UNIT=/etc/systemd/system/easypxe.service
CONF_DIR=/etc/easypxe
ENV_FILE=$CONF_DIR/easypxe.env
DATA_DIR=/var/lib/easypxe

VERSION=latest
LOCAL_BIN=""
DEPS=1
UNINSTALL=0
PURGE=0

say() { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
usage() {
	cat <<'EOF'
Usage: install.sh [options]
  --version vX.Y.Z   install this release instead of the latest
  --binary PATH      install a local easypxe binary (no download)
  --no-deps          do not install Samba and 7-Zip
  --uninstall        remove easypxe, keep settings and images
  --purge            with --uninstall: also delete settings, images and the easypxe user
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	--version) [ $# -ge 2 ] || die "--version needs a value"; VERSION=$2; shift ;;
	--binary) [ $# -ge 2 ] || die "--binary needs a path"; LOCAL_BIN=$2; shift ;;
	--no-deps) DEPS=0 ;;
	--uninstall) UNINSTALL=1 ;;
	--purge) PURGE=1 ;;
	-h | --help) usage; exit 0 ;;
	*) die "unknown option: $1" ;;
	esac
	shift
done

[ "$(id -u)" -eq 0 ] || die "run as root (sudo sh install.sh)"
[ "$(uname -s)" = Linux ] || die "easypxe runs on Linux only"
[ -d /run/systemd/system ] || die "systemd is required; without it, use the container image"

# ---------------------------------------------------------------- uninstall
if [ "$UNINSTALL" -eq 1 ]; then
	if [ -f "$UNIT" ]; then
		systemctl disable --now easypxe >/dev/null 2>&1 || true
		rm -f "$UNIT"
		systemctl daemon-reload
	fi
	rm -f "$BIN"
	say "easypxe removed."
	if [ "$PURGE" -eq 1 ]; then
		rm -rf "$CONF_DIR" "$DATA_DIR"
		if id easypxe >/dev/null 2>&1; then userdel easypxe >/dev/null 2>&1 || true; fi
		say "Settings, images and the easypxe user deleted."
	else
		say "Settings ($CONF_DIR) and images ($DATA_DIR) were kept. Delete them with: --uninstall --purge"
	fi
	say "Samba and 7-Zip stay installed (other programs may use them)."
	exit 0
fi

[ "$PURGE" -eq 0 ] || die "--purge only works together with --uninstall"

case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "unsupported CPU architecture: $(uname -m) (amd64 and arm64 are supported)" ;;
esac

# ------------------------------------------------------------- dependencies
# Samba serves Windows Setup its files; 7-Zip unpacks ISO images.
unit_active() { systemctl is-active --quiet "$1" 2>/dev/null; }
SAMBA_WAS_RUNNING=""
for u in smbd smb samba; do
	if unit_active "$u"; then SAMBA_WAS_RUNNING=$u; fi
done

install_deps() {
	if command -v apt-get >/dev/null; then
		export DEBIAN_FRONTEND=noninteractive
		apt-get update -qq
		apt-get install -y -qq --no-install-recommends samba ca-certificates curl >/dev/null
		apt-get install -y -qq --no-install-recommends 7zip >/dev/null 2>&1 ||
			apt-get install -y -qq --no-install-recommends p7zip-full >/dev/null
	elif command -v dnf >/dev/null; then
		dnf install -y -q samba curl
		dnf install -y -q 7zip 2>/dev/null || dnf install -y -q p7zip p7zip-plugins 2>/dev/null ||
			warn "7-Zip is not in your package sources (on RHEL/Alma/Rocky enable EPEL); ISO import needs it"
	elif command -v zypper >/dev/null; then
		zypper --non-interactive install samba curl 7zip >/dev/null ||
			zypper --non-interactive install samba curl p7zip-full >/dev/null
	elif command -v pacman >/dev/null; then
		pacman -Sy --noconfirm --needed samba curl 7zip >/dev/null
	else
		warn "unknown package manager: install Samba (smbd, smbpasswd) and 7-Zip (7z or 7zz) yourself"
		return 0
	fi
}

if [ "$DEPS" -eq 1 ]; then
	say "Installing Samba and 7-Zip..."
	install_deps
	# easypxe runs its own smbd with its own config. The distribution's
	# Samba service would hold port 445: turn it off if we just installed it.
	if [ -z "$SAMBA_WAS_RUNNING" ]; then
		for u in smbd nmbd smb nmb samba; do
			systemctl disable --now "$u" >/dev/null 2>&1 || true
		done
	fi
fi
if [ -n "$SAMBA_WAS_RUNNING" ]; then
	warn "a Samba server ($SAMBA_WAS_RUNNING) already runs on this host and holds port 445."
	warn "easypxe needs port 445 for its own share (Windows installs). It was left running;"
	warn "stop it (systemctl disable --now $SAMBA_WAS_RUNNING) or run easypxe on another host."
fi
command -v smbd >/dev/null || [ -x /usr/sbin/smbd ] || warn "smbd not found: Windows installs will not work"
command -v 7zz >/dev/null || command -v 7z >/dev/null || warn "7-Zip not found: ISO import will not work"

# ------------------------------------------------------------------ binary
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -n "$LOCAL_BIN" ]; then
	[ -f "$LOCAL_BIN" ] || die "no such file: $LOCAL_BIN"
	cp "$LOCAL_BIN" "$tmp/easypxe"
else
	command -v curl >/dev/null || die "curl is needed to download easypxe"
	if [ "$VERSION" = latest ]; then
		base="https://github.com/$REPO/releases/latest/download"
	else
		base="https://github.com/$REPO/releases/download/$VERSION"
	fi
	file="easypxe_linux_$ARCH.tar.gz"
	say "Downloading $file ($VERSION)..."
	curl -fsSL -o "$tmp/$file" "$base/$file" || die "download failed: $base/$file"
	curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || die "download failed: $base/SHA256SUMS"
	want=$(grep " $file\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
	got=$(sha256sum "$tmp/$file" | cut -d' ' -f1)
	[ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for $file"
	tar -xzf "$tmp/$file" -C "$tmp" easypxe
fi
chmod 0755 "$tmp/easypxe"
"$tmp/easypxe" -version >/dev/null 2>&1 || die "the easypxe binary does not run on this host"
NEW_VERSION=$("$tmp/easypxe" -version)
OLD_VERSION=""
[ -x "$BIN" ] && OLD_VERSION=$("$BIN" -version 2>/dev/null || true)
install -m 0755 "$tmp/easypxe" "$BIN"

# -------------------------------------------------------- user and settings
# The SMB share user (Samba maps it to this system account).
if ! id easypxe >/dev/null 2>&1; then
	useradd --system --no-create-home --shell /usr/sbin/nologin easypxe 2>/dev/null ||
		useradd -r -M -s /sbin/nologin easypxe
fi

NEW_PASSWORD=""
mkdir -p "$CONF_DIR" "$DATA_DIR"
chmod 0711 "$DATA_DIR"
if [ ! -f "$ENV_FILE" ]; then
	NEW_PASSWORD=$(tr -dc 'A-Za-z0-9' </dev/urandom | head -c 20)
	umask 077
	cat >"$ENV_FILE" <<EOF
# easypxe settings. Everything else is set in the web UI.
# After a change: systemctl restart easypxe
EASYPXE_ADMIN_PASSWORD=$NEW_PASSWORD
EASYPXE_DATA_DIR=$DATA_DIR
# EASYPXE_ADMIN_USER=admin
# EASYPXE_UI_PORT=8443
# EASYPXE_BOOT_PORT=8080
# EASYPXE_INTERFACE=eth0
# EASYPXE_TLS=on
# EASYPXE_TLS_CERT=/etc/easypxe/cert.pem
# EASYPXE_TLS_KEY=/etc/easypxe/key.pem
EOF
	umask 022
fi
chmod 0600 "$ENV_FILE"

# ----------------------------------------------------------------- service
cat >"$UNIT" <<EOF
[Unit]
Description=easypxe PXE boot server
Documentation=https://github.com/$REPO
After=network-online.target
Wants=network-online.target

[Service]
EnvironmentFile=$ENV_FILE
ExecStart=$BIN
Restart=on-failure
RestartSec=5
# Runs as root: it serves DHCP and TFTP and starts its own smbd.
ProtectSystem=full
ProtectHome=yes
PrivateTmp=yes
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable easypxe >/dev/null 2>&1
systemctl restart easypxe

sleep 2
systemctl is-active --quiet easypxe || die "easypxe did not start: journalctl -u easypxe -n 50"

# ------------------------------------------------------------------ result
ip=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1)
[ -n "$ip" ] || ip="<server>"
port=$(sed -n 's/^EASYPXE_UI_PORT=//p' "$ENV_FILE")
[ -n "$port" ] || port=8443

say ""
if [ -n "$OLD_VERSION" ]; then
	say "easypxe updated: $OLD_VERSION -> $NEW_VERSION"
else
	say "easypxe $NEW_VERSION is running."
fi
say "  Web UI:   https://$ip:$port  (self-signed certificate)"
say "  User:     admin"
if [ -n "$NEW_PASSWORD" ]; then
	say "  Password: $NEW_PASSWORD"
	say "            (stored in $ENV_FILE)"
else
	say "  Password: unchanged, see $ENV_FILE"
fi
say "  Logs:     journalctl -u easypxe -f"

if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active"; then
	say ""
	say "ufw is active. Open the easypxe ports with:"
	say "  ufw allow 67,69,4011/udp && ufw allow 445,8080,$port/tcp"
elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
	say ""
	say "firewalld is active. Open the easypxe ports with:"
	say "  firewall-cmd --permanent --add-port=67/udp --add-port=69/udp --add-port=4011/udp \\"
	say "    --add-port=445/tcp --add-port=8080/tcp --add-port=$port/tcp && firewall-cmd --reload"
fi
