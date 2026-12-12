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
	created_at: string;
	live: Live;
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
