<script lang="ts">
	import StatusBadge from './StatusBadge.svelte';
	import Meter from './Meter.svelte';
	import Icon from './Icon.svelte';
	import { fmtMB, fmtPct, typeLabels } from '#lib/format.ts';
	import { can } from '#lib/auth.svelte.ts';
	import type { Live, Server } from '#lib/types.ts';

	let {
		server,
		live,
		onaction
	}: { server: Server; live: Live; onaction: (id: string, action: string) => void } = $props();

	const s = $derived(live.stats);
	const running = $derived(live.status === 'running' || live.status === 'starting');
	const memPct = $derived(s && s.mem_limit_mb ? Math.min(100, (100 * s.mem_used_mb) / s.mem_limit_mb) : 0);
	const busy = $derived(['installing', 'starting', 'stopping', 'unknown'].includes(live.status));
</script>

<article class="tile server">
	<header>
		<div class="title">
			<a class="name" href={server.type === 'velocity' ? '/velocity' : `/servers/${server.id}`}>{server.name}</a>
			<StatusBadge status={live.status} title={live.message} />
		</div>
		<div class="value muted">
			{typeLabels[server.type]} {server.mc_version} · {server.agent_name} · :{server.port}
		</div>
	</header>

	<div class="screen readout">
		<dl class="stats">
			<div>
				<dt class="label">Joueurs</dt>
				<dd>{s?.players_known ? `${s.players}/${s.players_max}` : '—'}</dd>
			</div>
			<div>
				<dt class="label">TPS</dt>
				<dd title="Disponible avec le plugin compagnon">—</dd>
			</div>
			<div>
				<dt class="label">RAM</dt>
				<dd>{fmtMB(server.memory_mb)}</dd>
			</div>
		</dl>
		<Meter label="CPU" value={running ? s?.cpu_percent : 0} readout={running ? fmtPct(s?.cpu_percent) : '—'} />
		<Meter
			label="Mémoire"
			value={running ? memPct : 0}
			readout={running && s ? `${fmtMB(s.mem_used_mb)} / ${fmtMB(s.mem_limit_mb)}` : '—'}
		/>
	</div>

	{#if live.message && (live.status === 'error' || live.status === 'crashed')}
		<p class="alert small"><span class="led rec"></span><span>{live.message}</span></p>
	{/if}

	<footer>
		{#if can('moderator')}
			{#if running}
				<button
					class="round"
					aria-label="Arrêter {server.name}"
					title="Arrêter"
					disabled={busy && live.status !== 'starting'}
					onclick={() => onaction(server.id, 'stop')}
				>
					<Icon name="stop" />
				</button>
				<button
					class="round"
					aria-label="Redémarrer {server.name}"
					title="Redémarrer"
					disabled={live.status !== 'running'}
					onclick={() => onaction(server.id, 'restart')}
				>
					<Icon name="restart" />
				</button>
			{:else}
				<button
					class="round"
					aria-label="Démarrer {server.name}"
					title="Démarrer"
					disabled={busy}
					onclick={() => onaction(server.id, 'start')}
				>
					<Icon name="play" />
				</button>
			{/if}
		{/if}
		<span class="spacer"></span>
		<a class="btn compact" href="/servers/{server.id}?tab=console"><Icon name="terminal" size={16} />Console</a>
	</footer>
</article>

<style>
	.server {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	header {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.title {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 7px;
		flex-wrap: wrap;
	}
	.name {
		font-size: 18px;
		line-height: 1.1;
		color: var(--text);
		text-decoration: none;
	}
	.name:hover {
		color: var(--teal-text);
	}
	.readout {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.stats {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 7px;
		margin: 0;
	}
	.stats .label {
		font-size: 11px;
	}
	dd {
		margin: 4px 0 0;
		font-family: var(--mono);
		font-size: 17px;
		line-height: 1.1;
		color: var(--mustard);
		white-space: nowrap;
	}
	.alert {
		margin: 0;
	}
	footer {
		display: flex;
		align-items: center;
		gap: 12px;
		margin-top: auto;
	}
</style>
