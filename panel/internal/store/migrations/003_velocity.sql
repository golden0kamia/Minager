-- 003 : proxy Velocity géré comme un serveur (un seul par panel) et adresse
-- de publication des ports de chaque machine (adresses backend suggérées).

ALTER TABLE servers DROP CONSTRAINT IF EXISTS servers_type_check;
ALTER TABLE servers ADD CONSTRAINT servers_type_check CHECK (type IN ('paper', 'purpur', 'fabric', 'velocity'));
CREATE UNIQUE INDEX servers_single_velocity ON servers ((true)) WHERE type = 'velocity';

ALTER TABLE agents ADD COLUMN bind_addr TEXT NOT NULL DEFAULT '';
