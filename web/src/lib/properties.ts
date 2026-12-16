/** Champs typés et documentés de server.properties (onglet Paramètres). */
export type PropKind = 'text' | 'number' | 'bool' | 'select';

export interface PropDef {
	key: string;
	label: string;
	kind: PropKind;
	help?: string;
	options?: Record<string, string>;
	min?: number;
	max?: number;
	readonly?: boolean;
	warn?: string;
}

export interface PropGroup {
	title: string;
	props: PropDef[];
}

export const propGroups: PropGroup[] = [
	{
		title: 'Général',
		props: [
			{ key: 'motd', label: 'Message du jour (MOTD)', kind: 'text', help: 'Texte affiché dans la liste des serveurs (§ pour les couleurs).' },
			{ key: 'max-players', label: 'Joueurs max', kind: 'number', min: 0, max: 10000 },
			{
				key: 'difficulty',
				label: 'Difficulté',
				kind: 'select',
				options: { peaceful: 'Paisible', easy: 'Facile', normal: 'Normale', hard: 'Difficile' }
			},
			{
				key: 'gamemode',
				label: 'Mode de jeu',
				kind: 'select',
				options: { survival: 'Survie', creative: 'Créatif', adventure: 'Aventure', spectator: 'Spectateur' }
			},
			{ key: 'force-gamemode', label: 'Imposer le mode de jeu', kind: 'bool', help: 'Remet le mode par défaut à chaque connexion.' },
			{ key: 'hardcore', label: 'Hardcore', kind: 'bool' },
			{ key: 'pvp', label: 'PvP', kind: 'bool' },
			{ key: 'allow-flight', label: 'Autoriser le vol', kind: 'bool', help: 'Évite les expulsions « flying » avec certains plugins/mods.' },
			{ key: 'player-idle-timeout', label: 'Expulsion après inactivité (min)', kind: 'number', min: 0, help: '0 = jamais.' }
		]
	},
	{
		title: 'Monde',
		props: [
			{ key: 'level-name', label: 'Dossier du monde', kind: 'text' },
			{ key: 'level-seed', label: 'Graine', kind: 'text', help: 'Utilisée seulement à la génération du monde.' },
			{
				key: 'level-type',
				label: 'Type de monde',
				kind: 'select',
				options: {
					'minecraft:normal': 'Normal',
					'minecraft:flat': 'Plat',
					'minecraft:large_biomes': 'Grands biomes',
					'minecraft:amplified': 'Amplifié',
					'minecraft:single_biome_surface': 'Biome unique'
				}
			},
			{ key: 'generate-structures', label: 'Générer les structures', kind: 'bool' },
			{ key: 'allow-nether', label: 'Autoriser le Nether', kind: 'bool' },
			{ key: 'spawn-monsters', label: 'Monstres', kind: 'bool' },
			{ key: 'spawn-protection', label: 'Protection du spawn (blocs)', kind: 'number', min: 0 },
			{ key: 'max-world-size', label: 'Taille max du monde (rayon)', kind: 'number', min: 1, max: 29999984 }
		]
	},
	{
		title: 'Performances',
		props: [
			{ key: 'view-distance', label: 'Distance de vue (chunks)', kind: 'number', min: 3, max: 32 },
			{ key: 'simulation-distance', label: 'Distance de simulation (chunks)', kind: 'number', min: 3, max: 32 },
			{ key: 'max-tick-time', label: 'Watchdog (ms)', kind: 'number', min: -1, help: '-1 désactive l’arrêt sur tick trop long.' },
			{ key: 'network-compression-threshold', label: 'Seuil de compression réseau', kind: 'number', min: -1 },
			{ key: 'sync-chunk-writes', label: 'Écritures de chunks synchrones', kind: 'bool' }
		]
	},
	{
		title: 'Accès et sécurité',
		props: [
			{ key: 'white-list', label: 'Whitelist', kind: 'bool', help: 'Gérable aussi depuis l’onglet Joueurs.' },
			{ key: 'enforce-whitelist', label: 'Expulser les joueurs hors whitelist', kind: 'bool' },
			{
				key: 'op-permission-level',
				label: 'Niveau des opérateurs',
				kind: 'select',
				options: { '1': '1 — contourner le spawn', '2': '2 — commandes de triche', '3': '3 — modération', '4': '4 — tout' }
			},
			{ key: 'enable-command-block', label: 'Blocs de commande', kind: 'bool' },
			{ key: 'hide-online-players', label: 'Masquer la liste des joueurs', kind: 'bool' },
			{
				key: 'online-mode',
				label: 'Authentification Mojang (online-mode)',
				kind: 'bool',
				warn: 'Doit rester désactivé derrière Velocity : le proxy authentifie les joueurs.'
			},
			{ key: 'server-port', label: 'Port du serveur', kind: 'number', readonly: true, help: 'Géré par Minager.' }
		]
	},
	{
		title: 'Pack de ressources',
		props: [
			{ key: 'resource-pack', label: 'URL du pack', kind: 'text' },
			{ key: 'resource-pack-sha1', label: 'SHA-1 du pack', kind: 'text' },
			{ key: 'require-resource-pack', label: 'Pack obligatoire', kind: 'bool' }
		]
	}
];

export const knownKeys = new Set(propGroups.flatMap((g) => g.props.map((p) => p.key)));

/** Intervalles de sauvegarde planifiée proposés (heures, 0 = désactivé). */
export const backupIntervals: Record<number, string> = {
	0: 'Désactivées',
	1: 'Toutes les heures',
	2: 'Toutes les 2 h',
	3: 'Toutes les 3 h',
	6: 'Toutes les 6 h',
	12: 'Toutes les 12 h',
	24: 'Chaque jour',
	48: 'Tous les 2 jours',
	168: 'Chaque semaine'
};
