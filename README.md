# Minager

Interface web de gestion de serveurs Minecraft (Paper / Purpur / Fabric) répartis sur plusieurs machines, derrière un proxy Velocity.

Cahier des charges : [docs/SPEC.md](docs/SPEC.md) · installation : [docs/INSTALL.md](docs/INSTALL.md) · développement : [docs/DEV.md](docs/DEV.md)

## État

Jalon 1 (MVP) livré :

- enrôlement des machines par jeton à usage unique, mTLS panel ↔ agent (CA interne) ;
- création de serveurs Paper / Purpur / Fabric depuis l'UI (téléchargement vérifié du jar, EULA, conteneur Podman) ;
- démarrage / arrêt propre (`stop` puis kill) / redémarrage / suppression, détection de crash ;
- console temps réel (xterm.js) avec historique et autocomplétion ;
- tableau de bord temps réel (statut, CPU, RAM, disque, joueurs) et ressources des machines ;
- comptes et rôles (administrateur, modérateur, lecture seule), sessions cookie HttpOnly, CSRF, argon2id.

Onglets de gestion d'un serveur :

- **Joueurs** : connectés, whitelist, opérateurs, bannissements (pseudo et IP), expulsion, connexions récentes ;
- **Paramètres** : mémoire, image Java, options JVM (flags Aikar), redémarrage automatique après crash (backoff, limite de tentatives), sauvegardes planifiées et rétention, `server.properties` en champs typés ;
- **Plugins / Mods** : liste, activation / désactivation, envoi de `.jar`, suppression ;
- **Fichiers** : explorateur confiné au dossier du serveur, éditeur texte, envoi (glisser-déposer) et téléchargement ;
- **Sauvegardes** : archives `tar.zst` sur la machine de l'agent, à chaud (`save-off` / `save-all`), planifiées, téléchargement, restauration serveur arrêté.

Onglet principal **Velocity** (proxy, un par panel) :

- installation depuis l'UI (version Velocity, machine, port public) avec forwarding moderne et secret générés ;
- démarrage / arrêt (`end`) / redémarrage, console, paramètres JVM, plugins, fichiers et sauvegardes comme un serveur ;
- vue d'ensemble : joueurs connectés au proxy et serveur où ils se trouvent, état des serveurs du réseau ;
- **Configuration** de `velocity.toml` : MOTD, online-mode, mode de forwarding, serveurs déclarés (ajout en un clic des serveurs Minager), liste `try` ordonnée, hôtes forcés ; rechargement à chaud (`velocity reload`) ;
- configuration du forwarding moderne sur tous les serveurs (`config/paper-global.yml`, ou FabricProxy-Lite pour Fabric).

À venir : plugin compagnon (TPS/MSPT), historique TimescaleDB, plugin minager-velocity (graphe d'interconnexions), alertes multi-canaux, coloration syntaxique de l'éditeur.

## Installation

Télécharger les fichiers de la [dernière release](https://github.com/golden0kamia/Minager/releases/latest) (`gh release download -R golden0kamia/Minager`), puis, depuis ce dossier :

```bash
sh install-panel.sh --agent-url https://panel.mon-reseau.lan:8443        # machine centrale
sh install-agent.sh --token 'mgr1.…'                                     # chaque machine (commande affichée dans le panel)
```

Sans root : tout tourne sous un compte utilisateur (Podman rootless, systemd utilisateur). Prérequis : Linux, systemd, Podman ≥ 4.4. Détails, mise à jour et désinstallation : [docs/INSTALL.md](docs/INSTALL.md).

## Structure

| Dossier | Contenu |
|---|---|
| `panel/` | Backend central (Go) : API, auth, temps réel, CA des agents |
| `agent/` | Agent par machine (Go) : Podman, console, métriques |
| `internal/` | Code Go partagé : protocole panel ↔ agent, jetons d'enrôlement |
| `web/` | Frontend SvelteKit |
| `plugins/paper/` | Plugin compagnon Paper/Spigot/Purpur (à venir) |
| `plugins/fabric/` | Mod compagnon Fabric (à venir) |
| `plugins/velocity/` | Plugin Velocity (à venir) |
| `deploy/` | Containerfile, Quadlet, systemd |
| `tools/devdb/` | PostgreSQL embarqué pour le développement |
| `docs/` | Documentation |

## Démarrage rapide (développement)

```bash
make devdb          # terminal 1 : PostgreSQL local (port 5433)
make build web      # binaires dans bin/, front dans web/build
```

Puis lancer le panel et un agent (runtime `process`, sans Podman) : voir [docs/DEV.md](docs/DEV.md).
