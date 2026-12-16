import type { Status } from './types.ts';

export const statusLabels: Record<Status, string> = {
	installing: 'Installation',
	stopped: 'Arrêté',
	starting: 'Démarrage',
	running: 'En ligne',
	stopping: 'Arrêt',
	crashed: 'Crash',
	error: 'Erreur',
	unknown: 'Inconnu'
};

export const typeLabels: Record<string, string> = {
	paper: 'Paper',
	purpur: 'Purpur',
	fabric: 'Fabric',
	velocity: 'Velocity'
};

/** Types proposés à la création d'un serveur Minecraft (le proxy a sa page). */
export const serverTypeLabels: Record<string, string> = {
	paper: 'Paper',
	purpur: 'Purpur',
	fabric: 'Fabric'
};

export function fmtMB(mb: number | undefined | null): string {
	if (mb == null || isNaN(mb)) return '—';
	if (mb >= 1024) return `${(mb / 1024).toFixed(1)} Go`;
	return `${Math.round(mb)} Mo`;
}

export function fmtPct(p: number | undefined | null): string {
	if (p == null || isNaN(p)) return '—';
	return `${p.toFixed(p < 10 ? 1 : 0)} %`;
}

export function fmtBytes(b: number | undefined | null): string {
	if (b == null) return '—';
	const u = ['o', 'Ko', 'Mo', 'Go', 'To'];
	let i = 0;
	while (b >= 1024 && i < u.length - 1) {
		b /= 1024;
		i++;
	}
	return `${b.toFixed(i ? 1 : 0)} ${u[i]}`;
}

export function fmtDate(s: string | null | undefined): string {
	if (!s) return '—';
	return new Date(s).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' });
}

/** Flags JVM d'Aikar (recommandés par PaperMC). */
export const aikarFlags = [
	'-XX:+UseG1GC',
	'-XX:+ParallelRefProcEnabled',
	'-XX:MaxGCPauseMillis=200',
	'-XX:+UnlockExperimentalVMOptions',
	'-XX:+DisableExplicitGC',
	'-XX:+AlwaysPreTouch',
	'-XX:G1NewSizePercent=30',
	'-XX:G1MaxNewSizePercent=40',
	'-XX:G1HeapRegionSize=8M',
	'-XX:G1ReservePercent=20',
	'-XX:G1HeapWastePercent=5',
	'-XX:G1MixedGCCountTarget=4',
	'-XX:InitiatingHeapOccupancyPercent=15',
	'-XX:G1MixedGCLiveThresholdPercent=90',
	'-XX:SurvivorRatio=32',
	'-XX:+PerfDisableSharedMem',
	'-XX:MaxTenuringThreshold=1',
	'-Dusing.aikars.flags=https://mcflags.emc.gs',
	'-Daikars.new.flags=true'
];

/** Flags JVM recommandés pour Velocity (docs PaperMC). */
export const velocityFlags = [
	'-XX:+UseG1GC',
	'-XX:G1HeapRegionSize=4M',
	'-XX:+UnlockExperimentalVMOptions',
	'-XX:+ParallelRefProcEnabled',
	'-XX:+AlwaysPreTouch',
	'-XX:MaxInlineLevel=15'
];
