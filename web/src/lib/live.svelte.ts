import type { AgentLive, BackupStatus, HostStats, Live, ServerStats } from './types.ts';

type ConsoleHandler = {
	history: (lines: string[], error?: string) => void;
	line: (line: string) => void;
};

/**
 * Connexion WebSocket temps réel au panel (/api/ws) : statuts et métriques des
 * serveurs et machines, console des serveurs suivis. Reconnexion automatique.
 */
class LiveState {
	servers = $state<Record<string, Live>>({});
	agents = $state<Record<string, AgentLive>>({});
	connected = $state(false);
	/** Incrémenté quand la liste des serveurs change (création / suppression). */
	version = $state(0);
	/** Derniers points de métriques par serveur (graphiques de la session). */
	history = $state<Record<string, { t: number; cpu: number; mem: number; players: number }[]>>({});
	/** Dernier événement de sauvegarde / restauration par serveur. */
	backups = $state<Record<string, BackupStatus & { t: number }>>({});

	#ws: WebSocket | null = null;
	#consoles = new Map<string, Set<ConsoleHandler>>();
	#retry = 1000;
	#stopped = true;
	#timer: ReturnType<typeof setTimeout> | undefined;

	start() {
		if (!this.#stopped) return;
		this.#stopped = false;
		this.#connect();
	}

	stop() {
		this.#stopped = true;
		clearTimeout(this.#timer);
		this.#ws?.close();
		this.#ws = null;
		this.connected = false;
	}

	#connect() {
		const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
		const ws = new WebSocket(`${proto}//${location.host}/api/ws`);
		this.#ws = ws;
		ws.onopen = () => {
			this.connected = true;
			this.#retry = 1000;
			for (const id of this.#consoles.keys()) this.#send({ type: 'console.subscribe', id });
		};
		ws.onmessage = (ev) => this.#handle(JSON.parse(ev.data));
		ws.onclose = () => {
			this.connected = false;
			if (this.#ws !== ws || this.#stopped) return;
			this.#timer = setTimeout(() => this.#connect(), this.#retry);
			this.#retry = Math.min(this.#retry * 2, 15000);
		};
	}

	#send(msg: unknown) {
		if (this.#ws?.readyState === WebSocket.OPEN) this.#ws.send(JSON.stringify(msg));
	}

	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	#handle(m: any) {
		switch (m.type) {
			case 'snapshot':
				this.servers = m.servers ?? {};
				this.agents = m.agents ?? {};
				break;
			case 'server.status':
				this.servers[m.id] = m.live as Live;
				break;
			case 'server.stats': {
				const s = m.stats as ServerStats;
				const cur = this.servers[m.id];
				if (cur) cur.stats = s;
				const h = (this.history[m.id] ??= []);
				h.push({ t: Date.now(), cpu: s.cpu_percent, mem: s.mem_used_mb, players: s.players });
				if (h.length > 360) h.splice(0, h.length - 360); // 30 min à 5 s
				break;
			}
			case 'agent.status':
				this.agents[m.id] = m.agent as AgentLive;
				break;
			case 'host.stats': {
				const a = (this.agents[m.id] ??= { online: true });
				a.host = m.host as HostStats;
				break;
			}
			case 'backup.status':
				this.backups[m.id] = { ...(m.backup as BackupStatus), t: Date.now() };
				break;
			case 'servers.changed':
				this.version++;
				break;
			case 'console.history':
				for (const h of this.#consoles.get(m.id) ?? []) h.history(m.lines ?? [], m.error);
				break;
			case 'console.line':
				for (const h of this.#consoles.get(m.id) ?? []) h.line(m.line);
				break;
		}
	}

	/** Suit la console d'un serveur ; renvoie la fonction de désabonnement. */
	subscribeConsole(id: string, handler: ConsoleHandler): () => void {
		let set = this.#consoles.get(id);
		if (!set) {
			set = new Set();
			this.#consoles.set(id, set);
		}
		set.add(handler);
		this.#send({ type: 'console.subscribe', id });
		return () => {
			set.delete(handler);
			if (set.size === 0) {
				this.#consoles.delete(id);
				this.#send({ type: 'console.unsubscribe', id });
			}
		};
	}
}

export const live = new LiveState();
