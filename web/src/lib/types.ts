export type Role = 'admin' | 'moderator' | 'viewer';

export interface User {
	id: number;
	username: string;
	role: Role;
	created_at: string;
}

export type Status =
	| 'installing'
	| 'stopped'
	| 'starting'
	| 'running'
	| 'stopping'
	| 'crashed'
	| 'error'
	| 'unknown';

export interface ServerStats {
	id: string;
	cpu_percent: number;
	mem_used_mb: number;
	mem_limit_mb: number;
	net_rx_bytes: number;
	net_tx_bytes: number;
	disk_used_mb: number;
	players: number;
	players_max: number;
	players_known: boolean;
}

export interface Live {
	status: Status;
	message?: string;
	stats?: ServerStats | null;
	updated_at?: string;
}

export interface Server {
	id: string;
	agent_id: string;
	agent_name: string;
	name: string;
	type: 'paper' | 'purpur' | 'fabric';
	mc_version: string;
	memory_mb: number;
	port: number;
	java_image: string;
	jvm_flags: string[];
	auto_restart: boolean;
	auto_restart_max: number;
	backup_keep: number;
	backup_interval_hours: number;
	created_at: string;
	live: Live;
}

export interface FileEntry {
	name: string;
	dir: boolean;
	size: number;
	mod_time: string;
}

export interface FileList {
	path: string;
	entries: FileEntry[];
}

export interface Properties {
	keys: string[];
	values: Record<string, string>;
}

export interface PlayerEntry {
	uuid: string;
	name: string;
	level?: number;
}

export interface BanEntry {
	uuid?: string;
	name?: string;
	ip?: string;
	created?: string;
	source?: string;
	expires?: string;
	reason?: string;
}

export interface PlayersInfo {
	running: boolean;
	online: string[];
	whitelist_enabled: boolean;
	whitelist: PlayerEntry[];
	ops: PlayerEntry[];
	banned: BanEntry[];
	banned_ips: BanEntry[];
	history: { name: string; join: boolean; at: string }[];
}

export interface BackupInfo {
	name: string;
	size: number;
	created_at: string;
	auto: boolean;
}

export interface BackupList {
	backups: BackupInfo[];
	running?: '' | 'backup' | 'restore';
}

export interface BackupStatus {
	id: string;
	op: 'backup' | 'restore';
	running: boolean;
	name?: string;
	error?: string;
}

export interface HostStats {
	cpu_percent: number;
	mem_used_mb: number;
	mem_total_mb: number;
	disk_used_gb: number;
	disk_total_gb: number;
	load1: number;
}

export interface AgentLive {
	online: boolean;
	connected_at?: string;
	host?: HostStats | null;
}

export interface Agent {
	id: string;
	name: string;
	hostname: string;
	os: string;
	arch: string;
	cpus: number;
	mem_total_mb: number;
	agent_version: string;
	runtime: string;
	enrolled: boolean;
	created_at: string;
	last_seen: string | null;
	live: AgentLive;
}
