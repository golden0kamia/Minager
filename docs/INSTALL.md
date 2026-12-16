# Installation

Prérequis : Linux avec systemd et **Podman ≥ 4.4** (`apt install podman` / `dnf install podman`), amd64 ou arm64.

## 0. Récupérer la release

Le dépôt est privé : télécharger les fichiers de la [dernière release](https://github.com/golden0kamia/Minager/releases/latest) (connecté à GitHub), ou :

```bash
gh release download -R golden0kamia/Minager -D minager-release   # dernière version ; ou : gh release download v0.1.0 …
```

| Fichier | Pour |
|---|---|
| `install-panel.sh` + `minager-panel-image_linux_<arch>.tar.gz` | machine centrale (image du panel, chargée sans registre) |
| `install-agent.sh` + `minager-agent_linux_<arch>.tar.gz` | chaque machine Minecraft |
| `SHA256SUMS` | vérifiés automatiquement par les installeurs (à copier avec eux) |
| `minager-panel_linux_<arch>.tar.gz` | installation manuelle du panel sans conteneur |

Copier ces fichiers dans **un même dossier** sur chaque machine (`scp`, clé USB…) et lancer l'installeur depuis ce dossier : il utilise les fichiers posés à côté de lui. `<arch>` = `amd64` (PC/serveur x86) ou `arm64` (Raspberry Pi 4/5, Ampere…).

## 1. Panel (machine centrale)

```bash
cd minager-release
sudo sh install-panel.sh --agent-url https://panel.mon-reseau.lan:8443
```

Le script charge l'image du panel depuis l'archive, crée PostgreSQL/TimescaleDB + le panel en unités **Quadlet** (`/etc/containers/systemd`), génère les mots de passe dans `/etc/minager/` et affiche le **mot de passe admin** (une seule fois).

| Option | Défaut | Rôle |
|---|---|---|
| `--agent-url` | `https://<nom d'hôte>:8443` | URL du panel **vue des machines**, inscrite dans les jetons et le certificat |
| `--http-port` / `--http-bind` | `8080` / `127.0.0.1` | interface web |
| `--agent-port` | `8443` | port mTLS des agents (ouvert sur le réseau privé) |
| `--version` | celle de la release | version à installer |

- L'interface écoute sur `127.0.0.1:8080` : la publier via un reverse proxy HTTPS (Caddy, nginx…) puis mettre `MINAGER_SECURE_COOKIES=true` dans `/etc/minager/panel.env`.
- **Sauvegarder le volume `minager-panel`** (CA interne) : le perdre impose de ré-enrôler toutes les machines.
- Sans `sudo`, le script installe en unités utilisateur (`~/.config/containers/systemd`, configuration dans `~/.config/minager/`) : pratique pour essayer.
- Mise à jour : récupérer la nouvelle release et relancer le script depuis son dossier (mots de passe, base et CA conservés).
- Image depuis le registre plutôt que l'archive : `sudo podman login ghcr.io` (jeton GitHub avec `read:packages`) puis lancer `install-panel.sh` seul, ou avec `MINAGER_PANEL_IMAGE=ghcr.io/golden0kamia/minager-panel:<version>`.
- Journal : `journalctl -u minager-panel`. Mot de passe perdu : `sudo podman exec -e MINAGER_NEW_PASSWORD='…' minager-panel minager-panel reset-password admin`.

## 2. Agent (chaque machine Minecraft)

Dans le panel : **Machines → Ajouter une machine**, copier la commande affichée et la lancer sur la machine, depuis le dossier de la release, **en utilisateur normal** (Podman rootless) :

```bash
cd minager-release
sh install-agent.sh --token 'mgr1.…' --bind-addr 10.0.0.10
```

Le script vérifie la somme de contrôle, installe `~/.local/bin/minager-agent`, active `podman.socket` et le *linger* systemd, enrôle la machine et démarre le service utilisateur `minager-agent`.

| Option | Défaut | Rôle |
|---|---|---|
| `--token` | — | jeton d'enrôlement (usage unique, 24 h) |
| `--bind-addr` | `127.0.0.1` | IP **privée** où publier les ports des serveurs (Velocity doit pouvoir la joindre) |
| `--servers-dir` | `~/.local/share/minager-agent/servers` | dossier des serveurs |
| `--version` | celle de la release | version à installer |

- Configuration : `~/.config/minager/agent.env` ; journal : `journalctl --user-unit minager-agent -f`.
- Mise à jour : relancer le script de la nouvelle release, sans `--token`. Les serveurs en cours continuent de tourner.
- En root, le script installe un service système (`/usr/local/bin`, `/etc/minager/agent.env`, Podman root).
- Si `loginctl enable-linger` est refusé : `sudo loginctl enable-linger $USER` (sinon l'agent s'arrête à la déconnexion).

## Points d'attention

- Le dossier des serveurs doit accepter les FIFO (ext4, xfs, btrfs… **pas exFAT/FAT**) : la console passe par `<serveur>/.minager-console`. L'agent refuse de démarrer sinon.
- Chaque serveur tourne dans un conteneur `minager-<id>` (image `eclipse-temurin:<java>-jre` selon la version MC), données sur `/data`, limite mémoire = heap + max(1 Go, 30 %). Les conteneurs survivent à un redémarrage de l'agent.
- Les serveurs sont en `online-mode=false` : leurs ports ne doivent être joignables que depuis le réseau privé (seul Velocity est exposé à Internet).
- Supprimer un serveur déplace ses données dans `<servers-dir>/.deleted/`.
- Le proxy Velocity (onglet **Velocity**) tourne dans le réseau de l'hôte et écoute sur **toutes les interfaces** au port choisi : c'est le seul port à ouvrir sur Internet. Les adresses des serveurs proposées dans sa configuration utilisent le `--bind-addr` de chaque machine ; `bind` est imposé par Minager à chaque démarrage.
- Après « Configurer tous les serveurs » (forwarding moderne), redémarrer chaque serveur. Pour Fabric, installer le mod FabricProxy-Lite dans `mods/`.

## Désinstallation

```bash
# agent (utilisateur)
systemctl --user disable --now minager-agent
podman rm -f $(podman ps -aq --filter label=minager.server)    # conteneurs (données conservées)
rm ~/.local/bin/minager-agent ~/.config/systemd/user/minager-agent.service ~/.config/minager/agent.env

# panel (root)
sudo systemctl stop 'minager*'
sudo rm /etc/containers/systemd/minager*.container /etc/containers/systemd/minager*.volume /etc/containers/systemd/minager.network
sudo systemctl daemon-reload && sudo systemctl reset-failed
sudo podman volume rm minager-db minager-panel                 # efface la base et la CA
```

## Installation manuelle

Archives `minager-agent_linux_<arch>.tar.gz` et `minager-panel_linux_<arch>.tar.gz` : binaire statique + unité systemd (marche à suivre en en-tête) + exemple de configuration. Le binaire du panel embarque l'interface web ; il lui faut un PostgreSQL ≥ 15 (`MINAGER_DATABASE_URL`). Unités Quadlet de référence : [`deploy/quadlet/`](../deploy/quadlet).

## Publier une release (mainteneurs)

```bash
git tag v0.2.0 && git push origin v0.2.0
```

Le workflow [`release.yml`](../.github/workflows/release.yml) lance la CI, construit `dist/` avec `scripts/release.sh` (binaires, archives de l'image, installeurs, sommes ; en local : `make release VERSION=v0.2.0`, requiert Podman), crée la release GitHub et pousse aussi l'image multi-arch sur GHCR. Un tag avec suffixe (`v0.2.0-rc1`) donne une pré-release, sans le tag `latest` de l'image.
