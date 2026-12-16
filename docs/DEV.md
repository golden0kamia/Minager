# Développement

## Prérequis

- Go ≥ 1.26, Node ≥ 22.17 (npm), Java 21+ (pour le runtime `process`).
- Podman est facultatif : l'agent a un runtime `process` qui lance `java` directement. Pour tester le vrai runtime : `systemctl --user enable --now podman.socket` puis `--runtime podman` (défaut) et `make test-podman`.
- PostgreSQL non plus : `make devdb` lance un PostgreSQL embarqué (binaires téléchargés dans `~/.cache/minager-devdb`).

## Lancer la pile complète en local

```bash
# 1. Base de données (terminal 1)
make devdb                      # postgres://minager:minager@localhost:5433/minager

# 2. Panel (terminal 2)
make build web
MINAGER_DATABASE_URL='postgres://minager:minager@localhost:5433/minager?sslmode=disable' \
MINAGER_AGENT_URL=https://localhost:8443 \
MINAGER_ADMIN_PASSWORD='admin-dev-123' \
MINAGER_DATA_DIR=./data/panel \
MINAGER_WEB_DIR=web/build \
./bin/minager-panel             # http://localhost:8080, compte admin / admin-dev-123

# 3. Agent (terminal 3) : Machines → « Ajouter une machine » → copier le jeton
./bin/minager-agent enroll --token 'mgr1.…' --data-dir ./data/agent
./bin/minager-agent run --data-dir ./data/agent --runtime process
```

Front avec rechargement à chaud : `cd web && npm run dev` (http://localhost:5173, `/api` relayé vers le panel sur :8080, HTTP et WebSocket).

Mot de passe perdu : `MINAGER_DATABASE_URL=… MINAGER_NEW_PASSWORD=… ./bin/minager-panel reset-password admin`.

## Tests

| Commande | Contenu |
|---|---|
| `make test` | tests unitaires Go (`-race`) ; le test d'intégration du panel est ignoré |
| `make test-integration` | tout, y compris `panel/internal/api` sur PostgreSQL (`make devdb` lancé) |
| `make test-podman` | console du runtime Podman sur un vrai Podman rootless (image alpine) |
| `make web-check` | `svelte-check` (types TS/Svelte) |
| `make check` | vet + tests + web-check |

Le test d'intégration (`panel/internal/api/api_test.go`) **vide la base** (`TRUNCATE`) : ne jamais le pointer sur une base réelle.

## Architecture du code

```
internal/protocol      messages panel ↔ agent + Peer (requêtes/réponses/événements sur WebSocket)
internal/enrolltoken   jetons d'enrôlement (URL + empreinte CA + secret), TLS épinglé
panel/internal/store   PostgreSQL (pgx), migrations SQL embarquées (migrations/NNN_*.sql)
panel/internal/pki     CA interne, certificat serveur agents, signature des CSR
panel/internal/hub     état temps réel, connexions agents, diffusion navigateurs
panel/internal/api     HTTP navigateur (session cookie + CSRF + rôles) et point d'entrée agents (mTLS)
agent/internal/runtime Podman (API libpod sur socket Unix) ou process (dev)
agent/internal/manager cycle de vie, console, crash et redémarrage auto, métriques, joueurs, sauvegardes
agent/internal/files   accès fichiers confiné au dossier du serveur (os.Root : pas d'évasion par .. ni lien)
agent/internal/props   lecture/écriture de server.properties (commentaires et ordre conservés)
agent/internal/archive sauvegardes tar + zstd (création, extraction sûre)
agent/internal/link    connexion sortante agent → panel avec reconnexion
web/                   SvelteKit 3 (SPA, adapter-static) servie par le panel
```

Flux : l'agent ouvre une connexion WebSocket **sortante** vers `https://panel:8443/api/agent/ws` (certificat client). Le panel envoie des requêtes (`server.create`, `server.start`…), l'agent publie des événements (`server.status`, `server.stats`, `console.line`, `host.stats`). Les opérations longues (start/stop/restart/installation) répondent immédiatement ; le résultat arrive par les événements de statut.

## Pièges

- Le dépôt peut vivre sur exFAT (pas de liens symboliques) : `web/.npmrc` contient `bin-links=false` et les scripts npm appellent `node node_modules/…` directement. Ne pas les remplacer par `vite`/`svelte-kit` nus.
- SvelteKit 3 : configuration dans `vite.config.ts` (pas de `svelte.config.js`), alias `#lib/…` déclaré dans `package.json` (`imports`) avec extension explicite (`#lib/api.ts`), `$app/state` (pas `$app/stores`).
- Console Podman : **pas d'attach HTTP**. Sans TTY, Podman envoie EOF sur l'entrée standard du conteneur dès qu'une session attach se ferme (même `podman attach` en CLI) et la console du serveur meurt. Les commandes passent par le FIFO `<dossier du serveur>/.minager-console`, ouvert en lecture+écriture par le shell du conteneur (`runtime.consoleWrapper`). Le dossier des serveurs doit donc supporter les FIFO (pas exFAT/FAT ; l'agent le vérifie au démarrage).
- Le conteneur est recréé à chaque démarrage (`Podman.Start` → `Prepare`) : un changement de mémoire/JVM/image s'applique au prochain démarrage.
- Fichiers : le panel découpe envois et téléchargements en blocs de 1 Mio (`protocol.ChunkSize`, messages WebSocket ≤ 4 Mio en base64). Un envoi est écrit dans un fichier temporaire caché puis renommé à la fin : un `.jar` à moitié reçu n'est jamais chargé.
- Joueurs : les actions passent par la console (`whitelist add`, `ban`…) pour que le serveur résolve lui-même les UUID (derrière Velocity, l'UUID hors ligne serait faux) ; elles exigent donc un serveur démarré. Les messages récents sont préfixés `System chat: ` dans la console (Paper 26) : les regex de l'agent l'acceptent.
- Sauvegardes : `save-off` + `save-all flush` (attente de « Saved the game ») avant l'archive, `save-on` après ; un marqueur `<backups>/<id>/.save-off` réactive `save-on` si l'agent s'arrête en cours de route. `libraries/`, `versions/`, `cache/` et `logs/` sont exclus (régénérés au démarrage). La restauration exige un serveur arrêté et déplace les données courantes dans `.deleted/`.
- À la connexion d'un agent, le panel lui renvoie la spec de chacun de ses serveurs (`server.update`) : la base reste la source de vérité.
- Ajouter une migration = nouveau fichier `panel/internal/store/migrations/00N_nom.sql` ; ne jamais modifier une migration déjà appliquée.
- `MINAGER_AGENT_URL` est inscrite dans les jetons et dans le certificat serveur : la changer impose de ré-enrôler les agents si le nom d'hôte change.
