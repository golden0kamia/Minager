-- 002 : paramètres de redémarrage automatique et de sauvegarde par serveur.

ALTER TABLE servers
    ADD COLUMN auto_restart_max      INT NOT NULL DEFAULT 3 CHECK (auto_restart_max BETWEEN 1 AND 20),
    ADD COLUMN backup_keep           INT NOT NULL DEFAULT 7 CHECK (backup_keep BETWEEN 0 AND 1000),
    ADD COLUMN backup_interval_hours INT NOT NULL DEFAULT 0 CHECK (backup_interval_hours BETWEEN 0 AND 720);
