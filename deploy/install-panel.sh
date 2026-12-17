#!/bin/sh
# Installe ou met à jour le panel Minager (PostgreSQL/TimescaleDB + panel) avec
# Podman Quadlet. Requiert Podman ≥ 4.4 et systemd.
#
#   sh install-panel.sh --agent-url https://panel.lan:8443
#
# Lancé depuis le dossier des fichiers de la release, le script charge l'image
# depuis minager-panel-image_linux_<arch>.tar.gz (aucun accès à un registre
# requis) ; sinon il la tire de ghcr.io (« podman login ghcr.io » si privé).
#
# Sans root (recommandé) : Podman rootless + unités Quadlet utilisateur
# (~/.config/containers/systemd, configuration dans ~/.config/minager).
# En root : unités système (/etc/containers/systemd, /etc/minager).
# Relancer le script met à jour l'image (mots de passe et CA conservés).
#
# Options :
#   --agent-url URL     URL du point d'entrée agents vue des machines
#                       (défaut https://<nom d'hôte>:<agent-port>) — figée dans les jetons
#   --http-port PORT    port de l'interface web, publié sur 127.0.0.1 (défaut 8080)
#   --http-bind IP      adresse de publication de l'interface (défaut 127.0.0.1)
#   --agent-port PORT   port mTLS des agents, publié sur toutes les interfaces (défaut 8443)
#   --version vX.Y.Z    version (défaut : dernière)
# Variable MINAGER_PANEL_IMAGE : autre image (test local, miroir).
set -eu

REPO=golden0kamia/Minager
IMAGE_REPO=ghcr.io/golden0kamia/minager-panel
VERSION=latest
AGENT_URL=""
HTTP_PORT=8080
HTTP_BIND=127.0.0.1
AGENT_PORT=8443

say() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mattention :\033[0m %s\n' "$*" >&2; }
die() { printf '\033[1;31merreur :\033[0m %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case "$1" in
	--agent-url) AGENT_URL=${2:?}; shift 2 ;;
	--http-port) HTTP_PORT=${2:?}; shift 2 ;;
	--http-bind) HTTP_BIND=${2:?}; shift 2 ;;
	--agent-port) AGENT_PORT=${2:?}; shift 2 ;;
	--version) VERSION=${2:?}; shift 2 ;;
	*) die "option inconnue : $1" ;;
	esac
done

command -v podman >/dev/null 2>&1 || die "Podman n'est pas installé (Debian/Ubuntu : apt install podman ; Fedora/RHEL : dnf install podman)"
command -v systemctl >/dev/null 2>&1 || die "systemd requis"
command -v curl >/dev/null 2>&1 || die "curl requis"
PV=$(podman version --format '{{.Client.Version}}' 2>/dev/null || echo 0)
case "$PV" in 0* | 1.* | 2.* | 3.* | 4.[0-3].*) die "Podman ≥ 4.4 requis (Quadlet), trouvé : $PV" ;; esac

if [ "$(id -u)" = 0 ]; then
	MODE=system
	QDIR=/etc/containers/systemd
	CONF=/etc/minager
	WANTED=multi-user.target
	sysctl_() { systemctl "$@"; }
else
	MODE=user
	QDIR=${XDG_CONFIG_HOME:-$HOME/.config}/containers/systemd
	CONF=${XDG_CONFIG_HOME:-$HOME/.config}/minager
	WANTED=default.target
	sysctl_() { systemctl --user "$@"; }
	sysctl_ show-environment >/dev/null 2>&1 || die "systemd utilisateur indisponible : ouvrir une session directe en $(id -un) (SSH ou console), pas via « su » ou « sudo -u »"
	# Podman rootless : les images (PostgreSQL…) ont besoin d'une plage subuid/subgid.
	if [ "$(podman info --format '{{len .Host.IDMappings.UIDMap}}' 2>/dev/null || true)" = 1 ]; then
		die "aucune plage subuid/subgid pour $(id -un) : un administrateur doit lancer une fois « usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $(id -un) », puis « podman system migrate » et relancer ce script"
	fi
	# Ports < ip_unprivileged_port_start réservés à root.
	UNPRIV=$(cat /proc/sys/net/ipv4/ip_unprivileged_port_start 2>/dev/null || echo 1024)
	for p in "$HTTP_PORT" "$AGENT_PORT"; do
		case "$p" in '' | *[!0-9]*) die "port invalide : $p" ;; esac
		[ "$p" -ge "$UNPRIV" ] || die "port $p réservé à root sans privilège : choisir un port ≥ $UNPRIV"
	done
fi

# ---------- image ----------
case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "architecture non supportée : $(uname -m)" ;;
esac
SELF_DIR=""
case "$0" in */*) [ -f "$0" ] && SELF_DIR=$(cd "$(dirname "$0")" && pwd) ;; *) [ -f "$0" ] && SELF_DIR=$(pwd) ;; esac
ARCHIVE=${SELF_DIR:+$SELF_DIR/minager-panel-image_linux_$ARCH.tar.gz}
if [ -n "${MINAGER_PANEL_IMAGE:-}" ]; then
	IMAGE=$MINAGER_PANEL_IMAGE
elif [ -n "$ARCHIVE" ] && [ -f "$ARCHIVE" ]; then
	if [ -f "$SELF_DIR/SHA256SUMS" ]; then
		(cd "$SELF_DIR" && grep " minager-panel-image_linux_$ARCH.tar.gz\$" SHA256SUMS | sha256sum -c --quiet -) || die "somme de contrôle invalide : $ARCHIVE"
	fi
	say "chargement de l'image depuis $ARCHIVE"
	IMAGE=$(podman load -q -i "$ARCHIVE" | sed -n 's/^Loaded image[^:]*: *//p' | head -n1)
	[ -n "$IMAGE" ] || die "chargement de l'image impossible"
else
	if [ "$VERSION" = latest ]; then
		VERSION=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed 's|.*/tag/||')
		case "$VERSION" in v*) ;; *) die "dernière version introuvable" ;; esac
	fi
	IMAGE=$IMAGE_REPO:${VERSION#v}
fi
say "image : $IMAGE ($MODE)"

# ---------- configuration ----------
rand() { head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "$1"; }
mkdir -p "$QDIR" "$CONF"
chmod 700 "$CONF"
ADMIN_PW=""
if [ ! -f "$CONF/db.env" ]; then
	DB_PW=$(rand 32)
	umask 077
	cat >"$CONF/db.env" <<EOF
POSTGRES_USER=minager
POSTGRES_PASSWORD=$DB_PW
POSTGRES_DB=minager
EOF
	[ -z "$AGENT_URL" ] && AGENT_URL=https://$(hostname -f 2>/dev/null || hostname):$AGENT_PORT
	ADMIN_PW=$(rand 16)
	cat >"$CONF/panel.env" <<EOF
MINAGER_DATABASE_URL=postgres://minager:$DB_PW@minager-db:5432/minager?sslmode=disable
# URL des agents : figée dans les jetons et le certificat ; la changer impose de ré-enrôler.
MINAGER_AGENT_URL=$AGENT_URL
# Noms/IP supplémentaires du certificat agents (virgules)
#MINAGER_AGENT_SANS=
# true derrière un reverse proxy HTTPS
MINAGER_SECURE_COOKIES=false
# Mot de passe initial du compte admin (retiré après le premier démarrage)
MINAGER_ADMIN_PASSWORD=$ADMIN_PW
EOF
	umask 022
elif [ -n "$AGENT_URL" ] && ! grep -qx "MINAGER_AGENT_URL=$AGENT_URL" "$CONF/panel.env"; then
	sed -i "s|^MINAGER_AGENT_URL=.*|MINAGER_AGENT_URL=$AGENT_URL|" "$CONF/panel.env"
	warn "MINAGER_AGENT_URL modifiée : les machines déjà enrôlées sur un autre nom d'hôte devront être ré-enrôlées"
fi

say "unités Quadlet dans $QDIR"
cat >"$QDIR/minager.network" <<EOF
[Network]
NetworkName=minager
EOF
cat >"$QDIR/minager-db.volume" <<EOF
[Volume]
VolumeName=minager-db
EOF
cat >"$QDIR/minager-panel.volume" <<EOF
[Volume]
VolumeName=minager-panel
EOF
cat >"$QDIR/minager-db.container" <<EOF
# Généré par install-panel.sh
[Unit]
Description=Minager — PostgreSQL + TimescaleDB

[Container]
Image=docker.io/timescale/timescaledb:latest-pg17
ContainerName=minager-db
Network=minager.network
Volume=minager-db.volume:/var/lib/postgresql/data
EnvironmentFile=$CONF/db.env
HealthCmd=pg_isready -U minager
HealthInterval=10s
HealthStartupCmd=pg_isready -U minager
Notify=healthy

[Service]
Restart=always
TimeoutStartSec=300

[Install]
WantedBy=$WANTED
EOF
cat >"$QDIR/minager-panel.container" <<EOF
# Généré par install-panel.sh
[Unit]
Description=Minager — panel
Requires=minager-db.service
After=minager-db.service

[Container]
Image=$IMAGE
ContainerName=minager-panel
Network=minager.network
PublishPort=$HTTP_BIND:$HTTP_PORT:8080
PublishPort=$AGENT_PORT:8443
Volume=minager-panel.volume:/var/lib/minager:U
EnvironmentFile=$CONF/panel.env

[Service]
Restart=always
TimeoutStartSec=300

[Install]
WantedBy=$WANTED
EOF

if [ "$MODE" = user ] && [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null)" != yes ]; then
	loginctl enable-linger "$(id -un)" 2>/dev/null ||
		warn "« loginctl enable-linger » refusé : un administrateur doit lancer une fois « loginctl enable-linger $(id -un) », sinon le panel s'arrête à la déconnexion et ne démarre pas au boot"
fi

say "téléchargement des images et démarrage (peut prendre quelques minutes)"
podman image exists "$IMAGE" || podman pull -q "$IMAGE" >/dev/null || die "image introuvable : $IMAGE"
sysctl_ daemon-reload
sysctl_ start minager-db.service
sysctl_ restart minager-panel.service

i=0
until curl -fs -o /dev/null "http://127.0.0.1:$HTTP_PORT/" 2>/dev/null; do
	i=$((i + 1))
	[ $i -gt 60 ] && die "le panel ne répond pas, voir : journalctl $([ "$MODE" = user ] && echo --user-unit || echo -u) minager-panel"
	sleep 2
done

if grep -q '^MINAGER_ADMIN_PASSWORD=.' "$CONF/panel.env"; then
	[ -z "$ADMIN_PW" ] && ADMIN_PW=$(sed -n 's/^MINAGER_ADMIN_PASSWORD=//p' "$CONF/panel.env")
	sed -i 's/^MINAGER_ADMIN_PASSWORD=.*/MINAGER_ADMIN_PASSWORD=/' "$CONF/panel.env"
fi

say "panel prêt : http://$HTTP_BIND:$HTTP_PORT (à exposer via un reverse proxy HTTPS)"
say "point d'entrée agents : $(sed -n 's/^MINAGER_AGENT_URL=//p' "$CONF/panel.env")"
if [ -n "$ADMIN_PW" ]; then
	printf '\n  Compte : admin\n  Mot de passe : %s   (à changer dans « Mon compte »)\n\n' "$ADMIN_PW"
fi
say "configuration : $CONF — sauvegarder le volume « minager-panel » (CA interne)"
