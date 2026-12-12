# Déploiement

> Fichiers dans [`deploy/`](../deploy). Les unités Quadlet et systemd n'ont pas encore été éprouvées en production : à valider sur la première installation.

## Panel (machine centrale)

```bash
podman build -f deploy/Containerfile.panel -t localhost/minager-panel:latest .
sudo install -d /etc/minager
sudo install -m600 deploy/db.env.example /etc/minager/db.env       # changer le mot de passe
sudo install -m600 deploy/panel.env.example /etc/minager/panel.env # même mot de passe + MINAGER_AGENT_URL
sudo cp deploy/quadlet/* /etc/containers/systemd/
sudo systemctl daemon-reload
sudo systemctl start minager-panel   # démarre aussi minager-db
journalctl -u minager-panel          # mot de passe admin si MINAGER_ADMIN_PASSWORD absent
```

- Interface web : `127.0.0.1:8080`, à exposer via un reverse proxy HTTPS (`MINAGER_SECURE_COOKIES=true`), ou directement avec `MINAGER_TLS_CERT` / `MINAGER_TLS_KEY`.
- Point d'entrée agents : port **8443** (TLS, CA interne générée au premier démarrage dans le volume `minager-panel`). **Sauvegarder ce volume** : perdre la CA impose de ré-enrôler toutes les machines.

## Agent (chaque machine Minecraft)

Podman rootless recommandé, avec l'unité utilisateur [`deploy/systemd/minager-agent.service`](../deploy/systemd/minager-agent.service) :

```bash
make agent && install -m755 bin/minager-agent ~/.local/bin/
systemctl --user enable --now podman.socket
loginctl enable-linger "$USER"
install -Dm600 deploy/agent.env.example ~/.config/minager/agent.env   # MINAGER_BIND_ADDR = IP privée
~/.local/bin/minager-agent enroll --token 'mgr1.…'                     # jeton : panel → Machines
install -Dm644 deploy/systemd/minager-agent.service ~/.config/systemd/user/minager-agent.service
systemctl --user enable --now minager-agent
```

- Chaque serveur tourne dans un conteneur `minager-<id>` (image `eclipse-temurin:<java>-jre` choisie selon la version MC), données montées sur `/data`.
- Le dossier des serveurs doit être sur un système de fichiers acceptant les FIFO (ext4, xfs, btrfs… pas exFAT/FAT) : la console passe par `<serveur>/.minager-console`.
- Le port du serveur est publié sur `MINAGER_BIND_ADDR` uniquement (défaut `127.0.0.1`) : les serveurs sont en `online-mode=false`, seul Velocity doit être exposé.
- Limite mémoire du conteneur = heap + max(1 Go, 30 %).
- Les conteneurs survivent à un redémarrage de l'agent ; l'agent se raccroche à leur console.
- Supprimer un serveur déplace ses données dans `<servers-dir>/.deleted/`.
