# Minager — Cahier des charges

Interface web de gestion de serveurs Minecraft répartis sur plusieurs machines, exposés via un proxy Velocity.

## 1. Architecture

```
                 Internet
                    │  (seul port exposé : Velocity 25565)
                    ▼
            ┌───────────────┐
            │   Velocity    │◄── plugin minager-velocity
            └──────┬────────┘
                   │ réseau privé
   ┌───────────────┼────────────────┐
   ▼               ▼                ▼
┌────────┐    ┌────────┐       ┌────────┐
│Agent A │    │Agent B │  ...  │Agent N │   (Go, Linux, Podman)
│ └ MC 1 │    │ └ MC 3 │       │        │   conteneurs Paper / Fabric
│ └ MC 2 │    │        │       │        │   + plugin/mod minager-companion
└───┬────┘    └───┬────┘       └───┬────┘
    └─────────────┼────────────────┘
                  │ HTTPS + WebSocket (mTLS)
           ┌──────▼───────┐      ┌────────────────────────┐
           │  Panel (Go)  │◄────►│ PostgreSQL + TimescaleDB│
           └──────┬───────┘      └────────────────────────┘
                  │ HTTPS
           ┌──────▼───────┐
           │ Web SvelteKit│  (navigateur)
           └──────────────┘
```

| Composant | Techno | Rôle |
|---|---|---|
| `panel/` | Go | API REST + WebSocket pour le front, auth/rôles, agrégation, historique, alertes, planification |
| `agent/` | Go | Pilote Podman, cycle de vie des serveurs, console, fichiers, sauvegardes locales, métriques conteneur |
| `web/` | SvelteKit | Interface utilisateur (thème sombre, responsive) |
| `plugins/paper/` | Java (Paper API) | Compagnon : TPS, MSPT, joueurs, mondes → agent |
| `plugins/fabric/` | Java (Fabric API) | Idem pour Fabric |
| `plugins/velocity/` | Java (Velocity API) | Stats proxy, topologie, transferts de joueurs → agent/panel |
| DB | PostgreSQL + TimescaleDB | Données métier + séries temporelles |

### Réseau et sécurité
- Seul Velocity est accessible depuis l'extérieur. Les serveurs backend écoutent uniquement sur le réseau privé (`online-mode=false` + forwarding moderne Velocity avec secret).
- Panel ↔ agent : **mTLS** (CA interne générée par le panel, certificat par agent à l'enrôlement via un jeton à usage unique).
- Plugin compagnon ↔ agent : socket local (localhost / socket Unix monté dans le conteneur) + jeton par serveur.
- Front ↔ panel : HTTPS, session par cookie HttpOnly, CSRF, mots de passe argon2id.

## 2. Rôles

| Action | Admin | Modérateur | Lecture seule |
|---|:-:|:-:|:-:|
| Voir dashboards, stats, console (lecture) | ✓ | ✓ | ✓ |
| Envoyer des commandes console | ✓ | ✓ | |
| Start / stop / restart | ✓ | ✓ | |
| Gestion joueurs (whitelist, ban, op, kick) | ✓ | ✓ | |
| Sauvegardes (lancer / restaurer) | ✓ | lancer | |
| Paramètres, fichiers, plugins/mods | ✓ | | |
| Créer / supprimer serveurs, agents | ✓ | | |
| Utilisateurs, alertes, canaux | ✓ | | |

## 3. Interface

### 3.1 Accueil — vue d'ensemble
- Grille de cartes, une par serveur (+ une carte Velocity en tête).
- Carte : nom, type/version, machine, statut (en ligne / arrêté / démarrage / crash), joueurs `x/max`, TPS, CPU %, RAM utilisée/allouée, boutons start/stop/restart.
- Mise à jour temps réel (WebSocket).
- Filtres : machine, statut, type.

### 3.2 Page serveur
Onglets :
1. **Vue d'ensemble** — graphiques TPS/MSPT, CPU, RAM, disque, réseau, joueurs ; plage : 1 h / 24 h / 7 j ; liste des joueurs connectés (avatar, ping, monde, temps de jeu).
2. **Terminal** — console temps réel (xterm.js), historique, saisie de commandes avec autocomplétion basique.
3. **Joueurs** — whitelist, bans, ops, kick ; historique des connexions.
4. **Paramètres** — formulaires dédiés :
   - `server.properties` (champs typés et documentés),
   - arguments Java (RAM min/max, flags prédéfinis type Aikar, version de Java),
   - redémarrage automatique (on/off, nombre max de tentatives).
5. **Plugins / Mods** — liste, activation/désactivation, upload, suppression ; (v2 : recherche Modrinth/Hangar).
6. **Fichiers** — explorateur + éditeur générique (Monaco/CodeMirror) avec coloration YAML/TOML/JSON/properties ; upload/download.
7. **Sauvegardes** — liste, lancement manuel, planification (cron), rétention, restauration.

### 3.3 Page Velocity
- Stats : joueurs totaux, ping moyen, CPU/RAM du proxy, historique.
- **Graphe d'interconnexions temps réel** : nœud proxy au centre, nœuds serveurs (couleur = statut, taille = nb joueurs), joueurs représentés sur leur serveur, animation des transferts entre serveurs.
- Configuration : liste des serveurs déclarés, serveurs `try`, forced hosts (édition de `velocity.toml`).

### 3.4 Administration
- Machines (agents) : enrôlement, état, ressources hôte.
- Utilisateurs et rôles.
- Alertes : règles et canaux.

### 3.5 Général
- Thème sombre par défaut, responsive mobile (cartes empilées, onglets en menu déroulant).

## 4. Fonctionnalités de gestion

### 4.1 Cycle de vie
- Création depuis l'UI : choix machine, type (Paper / Purpur / Fabric), version MC, RAM, port interne → l'agent télécharge le jar, crée le conteneur Podman, installe le compagnon et l'enregistre automatiquement dans Velocity.
- Start / stop (commande `stop` propre, puis kill après timeout) / restart / suppression.
- **Redémarrage automatique après crash** (détection : sortie de processus non demandée ou absence de heartbeat du compagnon), avec backoff et limite de tentatives → alerte si abandon.

### 4.2 Sauvegardes
- Stockées **sur la machine de l'agent** (répertoire configurable).
- Manuelles ou planifiées, `save-off`/`save-all` avant archive, compression zstd/tar.
- Rétention (nombre ou âge), restauration (serveur arrêté), téléchargement.

### 4.3 Métriques
- Agent : CPU, RAM, disque, réseau par conteneur (stats Podman) + ressources hôte.
- Compagnon : TPS, MSPT, joueurs, entités/chunks par monde.
- Fréquence : 5 s temps réel ; stockage TimescaleDB avec agrégats continus (1 min, 1 h) ; rétention brute 48 h, agrégats 30 j.

### 4.4 Alertes
- Événements : crash, serveur injoignable, agent déconnecté, RAM/CPU/disque au-dessus d'un seuil, TPS bas, échec de sauvegarde.
- Canaux configurables et extensibles (interface `Notifier` en Go) : Discord, Telegram, Pushbullet, webhook générique, email (SMTP) ; extension via [shoutrrr](https://github.com/containrrr/shoutrrr) à évaluer.
- Anti-spam : regroupement et délai minimal entre alertes identiques.

## 5. Données (aperçu)
- `users`, `roles`, `sessions`
- `agents` (id, nom, hôte, certificat, dernier contact)
- `servers` (id, agent_id, type, version, ports, config JVM, auto_restart…)
- `backups`, `backup_schedules`
- `alert_rules`, `alert_channels`, `alert_events`
- Hypertables : `server_metrics`, `host_metrics`, `proxy_metrics`, `player_sessions`

## 6. Jalons proposés
1. **MVP** : agent + panel + front ; enrôlement mTLS ; création/start/stop d'un serveur Paper sous Podman ; console ; dashboard temps réel.
2. Plugin compagnon Paper + Fabric ; historique TimescaleDB ; graphiques.
3. Velocity : plugin, page proxy, graphe d'interconnexions.
4. Paramètres (formulaires + éditeur), fichiers, plugins/mods, joueurs.
5. Sauvegardes, redémarrage automatique, alertes multi-canaux.
6. Rôles complets, finitions UI/mobile.
