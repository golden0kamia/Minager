<script lang="ts">
	import Sparkline from './Sparkline.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { fmtBytes, fmtMB, fmtPct } from '#lib/format.ts';
	import type { Live } from '#lib/types.ts';

	/** Tuiles de métriques temps réel (session en cours) d'un serveur. */
	let { serverId, lv }: { serverId: string; lv: Live } = $props();

	const st = $derived(lv.stats);
	const running = $derived(lv.status === 'running' || lv.status === 'starting');
	const hist = $derived(live.history[serverId] ?? []);
	const memPct = $derived(st && st.mem_limit_mb ? Math.min(100, (100 * st.mem_used_mb) / st.mem_limit_mb) : 0);
</script>

<div class="grid tiles">
	<div class="tile">
		<span class="label">Processeur</span>
		<div class="screen">
			<div class="big">{running ? fmtPct(st?.cpu_percent) : '—'}</div>
			<Sparkline values={hist.map((h) => h.cpu)} color="var(--accent)" />
		</div>
	</div>
	<div class="tile">
		<span class="label">Mémoire</span>
		<div class="screen">
			<div class="big">{running && st ? `${fmtMB(st.mem_used_mb)} / ${fmtMB(st.mem_limit_mb)}` : '—'}</div>
			<Sparkline values={hist.map((h) => h.mem)} max={st?.mem_limit_mb} color="var(--scr-teal)" />
		</div>
		<div
			class="progress"
			role="progressbar"
			aria-label="Mémoire utilisée"
			aria-valuemin={0}
			aria-valuemax={100}
			aria-valuenow={Math.round(running ? memPct : 0)}
		>
			<span style="width: {running ? memPct : 0}%"></span>
		</div>
	</div>
	<div class="tile">
		<span class="label">Joueurs</span>
		<div class="screen">
			<div class="big">{st?.players_known ? `${st.players}/${st.players_max}` : '—'}</div>
			<Sparkline values={hist.map((h) => h.players)} color="var(--mustard)" />
		</div>
	</div>
	<div class="tile">
		<span class="label">Disque · Réseau</span>
		<div class="screen net">
			<div class="big">{st ? fmtMB(st.disk_used_mb) : '—'}</div>
			<div class="io">
				<span class="label">Reçu</span><span class="value">{fmtBytes(st?.net_rx_bytes)}</span>
				<span class="label">Envoyé</span><span class="value">{fmtBytes(st?.net_tx_bytes)}</span>
			</div>
		</div>
	</div>
</div>

<style>
	.tiles {
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.tile .screen {
		display: flex;
		flex-direction: column;
		gap: 7px;
		flex: 1;
	}
	.big {
		font-family: var(--mono);
		font-size: 18px;
		line-height: 1.15;
		color: var(--mustard);
	}
	.io {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 6px 10px;
		align-items: baseline;
		margin-top: auto;
	}
	.io .label {
		font-size: 11px;
	}
	.io .value {
		text-align: right;
	}
</style>
