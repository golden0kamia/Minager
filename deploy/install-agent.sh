#!/bin/sh
# Installe ou met à jour l'agent Minager sur une machine Minecraft.
#
#   sh install-agent.sh --token 'mgr1.…' --bind-addr 10.0.0.10
#
# Lancé depuis le dossier des fichiers de la release (install-agent.sh,
# minager-agent_linux_<arch>.tar.gz, SHA256SUMS), le script les utilise ;
# sinon il les télécharge depuis GitHub (dépôt public uniquement).
#
# Sans root : Podman rootless + unité systemd utilisateur (recommandé).
# En root   : Podman système + unité systemd système.
# Relancer le script met l'agent à jour (l'identité mTLS est conservée).
#
# Options :
#   --token JETON        jeton d'enrôlement (panel → Machines → Ajouter une machine)
#   --bind-addr IP       IP privée où publier les ports Minecraft (défaut 127.0.0.1)
#   --servers-dir DIR    dossier des serveurs (ext4/xfs/btrfs, pas exFAT)
#   --version vX.Y.Z     version à installer (défaut : dernière)
#   --no-start           installer sans démarrer le service
# Variable MINAGER_RELEASE_URL : autre source des fichiers (miroir, test local).
set -eu

REPO_URL=https://github.com/golden0kamia/Minager
VERSION=latest
TOKEN=""
BIND_ADDR=""
SERVERS_DIR=""
START=1

say() { printf '\033[1;32m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mattention :\033[0m %s\n' "$*" >&2; }
die() { printf '\033[1;31merreur :\033[0m %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case "$1" in
	--token) TOKEN=${2:?}; shift 2 ;;
	--bind-addr) BIND_ADDR=${2:?}; shift 2 ;;
	--servers-dir) SERVERS_DIR=${2:?}; shift 2 ;;
	--version) VERSION=${2:?}; shift 2 ;;
	--no-start) START=0; shift ;;
	-h | --help) sed -n '2,20p' "$0" 2>/dev/null || true; exit 0 ;;
	*) die "option inconnue : $1" ;;
	esac
done

# ---------- prérequis ----------
[ "$(uname -s)" = Linux ] || die "Linux uniquement"
case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "architecture non supportée : $(uname -m)" ;;
esac
for c in tar sha256sum systemctl; do
	command -v "$c" >/dev/null 2>&1 || die "commande requise absente : $c"
done
if command -v curl >/dev/null 2>&1; then
	download() { curl -fsSL --retry 3 -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	download() { wget -q -O "$2" "$1"; }
else
	download() { die "curl ou wget requis pour télécharger $1"; }
fi
command -v podman >/dev/null 2>&1 || die "Podman n'est pas installé (Debian/Ubuntu : apt install podman ; Fedora/RHEL : dnf install podman)"

if [ "$(id -u)" = 0 ]; then
	MODE=system
	BIN_DIR=/usr/local/bin
	UNIT_DIR=/etc/systemd/system
	ENV_FILE=/etc/minager/agent.env
	DATA_DIR=/var/lib/minager-agent
	SOCKET=/run/podman/podman.sock
	sysctl_() { systemctl "$@"; }
else
	MODE=user
	BIN_DIR=$HOME/.local/bin
	UNIT_DIR=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
	ENV_FILE=${XDG_CONFIG_HOME:-$HOME/.config}/minager/agent.env
	DATA_DIR=${XDG_DATA_HOME:-$HOME/.local/share}/minager-agent
	SOCKET=${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock
	sysctl_() { systemctl --user "$@"; }
	sysctl_ show-environment >/dev/null 2>&1 || die "systemd utilisateur indisponible : ouvrir une session directe en $(id -un) (SSH ou console), pas via « su » ou « sudo -u »"
	# Podman rootless : les images Java ont besoin d'une plage subuid/subgid.
	if [ "$(podman info --format '{{len .Host.IDMappings.UIDMap}}' 2>/dev/null || true)" = 1 ]; then
		die "aucune plage subuid/subgid pour $(id -un) : un administrateur doit lancer une fois « usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $(id -un) », puis « podman system migrate » et relancer ce script"
	fi
fi

NAME=minager-agent_linux_$ARCH
SELF_DIR=""
case "$0" in */*) [ -f "$0" ] && SELF_DIR=$(cd "$(dirname "$0")" && pwd) ;; *) [ -f "$0" ] && SELF_DIR=$(pwd) ;; esac
if [ -n "$SELF_DIR" ] && [ -f "$SELF_DIR/$NAME.tar.gz" ] && [ -z "${MINAGER_RELEASE_URL:-}" ]; then
	BASE=$SELF_DIR
elif [ -n "${MINAGER_RELEASE_URL:-}" ]; then
	BASE=${MINAGER_RELEASE_URL%/}
elif [ "$VERSION" = latest ]; then
	BASE=$REPO_URL/releases/latest/download
else
	BASE=$REPO_URL/releases/download/$VERSION
fi

fetch() { # source destination : fichier local (dossier de la release) ou URL
	case "$1" in
	/*) cp "$1" "$2" ;;
	*) download "$1" "$2" ;;
	esac
}

# ---------- récupération ----------
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM
say "récupération de $NAME depuis $BASE"
fetch "$BASE/$NAME.tar.gz" "$TMP/$NAME.tar.gz" || die "téléchargement impossible : $BASE/$NAME.tar.gz"
fetch "$BASE/SHA256SUMS" "$TMP/SHA256SUMS" || die "téléchargement impossible : $BASE/SHA256SUMS"
(cd "$TMP" && grep " $NAME.tar.gz\$" SHA256SUMS | sha256sum -c --quiet -) || die "somme de contrôle invalide"
tar -C "$TMP" -xzf "$TMP/$NAME.tar.gz"

# ---------- installation ----------
say "installation ($MODE) dans $BIN_DIR"
mkdir -p "$BIN_DIR" "$UNIT_DIR" "$(dirname "$ENV_FILE")"
install -m755 "$TMP/$NAME/minager-agent" "$BIN_DIR/.minager-agent.new"
mv -f "$BIN_DIR/.minager-agent.new" "$BIN_DIR/minager-agent" # renommage atomique : OK même en cours d'exécution
"$BIN_DIR/minager-agent" version

set_env() { # clé valeur
	if grep -q "^$1=" "$ENV_FILE" 2>/dev/null; then
		sed -i "s|^$1=.*|$1=$2|" "$ENV_FILE"
	else
		printf '%s=%s\n' "$1" "$2" >>"$ENV_FILE"
	fi
}
if [ ! -f "$ENV_FILE" ]; then
	umask 077
	printf '# Configuration de minager-agent (voir minager-agent run -h)\n' >"$ENV_FILE"
	set_env MINAGER_BIND_ADDR "${BIND_ADDR:-127.0.0.1}"
	umask 022
fi
[ -n "$BIND_ADDR" ] && set_env MINAGER_BIND_ADDR "$BIND_ADDR"
[ -n "$SERVERS_DIR" ] && set_env MINAGER_SERVERS_DIR "$SERVERS_DIR"
set_env MINAGER_DATA_DIR "$DATA_DIR"
set_env MINAGER_PODMAN_SOCKET "$SOCKET"

if [ "$MODE" = user ]; then
	WANTED=default.target
	EXTRA=""
else
	WANTED=multi-user.target
	EXTRA="NoNewPrivileges=true"
fi
cat >"$UNIT_DIR/minager-agent.service" <<EOF
# Généré par install-agent.sh
[Unit]
Description=Minager — agent
Requires=podman.socket
After=network-online.target podman.socket

[Service]
Type=simple
EnvironmentFile=$ENV_FILE
ExecStart=$BIN_DIR/minager-agent run
Restart=always
RestartSec=5
$EXTRA

[Install]
WantedBy=$WANTED
EOF

say "activation de podman.socket"
sysctl_ daemon-reload
sysctl_ enable --now podman.socket
if [ "$MODE" = user ]; then
	if [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null)" != yes ]; then
		loginctl enable-linger "$(id -un)" 2>/dev/null ||
			warn "« loginctl enable-linger » refusé : un administrateur doit lancer une fois « loginctl enable-linger $(id -un) », sinon l'agent s'arrête à la déconnexion et ne démarre pas au boot"
	fi
fi

# ---------- enrôlement ----------
if [ -n "$TOKEN" ]; then
	if [ -f "$DATA_DIR/agent.json" ]; then
		warn "machine déjà enrôlée ($DATA_DIR) : ré-enrôlement avec le nouveau jeton"
	fi
	say "enrôlement"
	"$BIN_DIR/minager-agent" enroll --token "$TOKEN" --data-dir "$DATA_DIR"
fi
if [ ! -f "$DATA_DIR/agent.json" ]; then
	warn "machine non enrôlée : relancer avec --token (panel → Machines → Ajouter une machine)"
	START=0
fi

if [ "$START" = 1 ]; then
	say "démarrage du service"
	sysctl_ enable minager-agent.service >/dev/null 2>&1
	sysctl_ restart minager-agent.service
	sleep 2
	if sysctl_ is-active --quiet minager-agent.service; then
		say "agent actif. Journal : journalctl $([ "$MODE" = user ] && echo --user-unit || echo -u) minager-agent -f"
	else
		die "le service ne démarre pas, voir : journalctl $([ "$MODE" = user ] && echo --user-unit || echo -u) minager-agent"
	fi
fi
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) [ "$MODE" = user ] && warn "$BIN_DIR n'est pas dans le PATH" ;; esac
exit 0
