# Minager

Interface web de gestion de serveurs Minecraft (Paper / Fabric) répartis sur plusieurs machines, derrière un proxy Velocity.

Voir le cahier des charges : [docs/SPEC.md](docs/SPEC.md)

## Structure

| Dossier | Contenu |
|---|---|
| `panel/` | Backend central (Go) : API, auth, historique, alertes |
| `agent/` | Agent par machine (Go) : Podman, console, fichiers, sauvegardes |
| `web/` | Frontend SvelteKit |
| `plugins/paper/` | Plugin compagnon Paper/Spigot/Purpur |
| `plugins/fabric/` | Mod compagnon Fabric |
| `plugins/velocity/` | Plugin Velocity (stats, topologie) |
| `deploy/` | Fichiers Podman / Quadlet / systemd |
| `docs/` | Documentation |
