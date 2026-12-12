<script lang="ts">
	import StatusBadge from './StatusBadge.svelte';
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

<article class="card server">
	<header class="row">
		<a class="name" href="/servers/{server.id}">{server.name}</a>
		<span class="spacer"></span>
		<StatusBadge status={live.status} title={live.message} />
	</header>
	<div class="meta muted small">
		{typeLabels[server.type]} {server.mc_version} · {server.agent_name} · port {server.port}
	</div>

	<dl class="stats">
		<div>
			<dt>Joueurs</dt>
			<dd>{s?.players_known ? `${s.players}/${s.players_max}` : '—'}</dd>
		</div>
		<div>
			<dt>TPS</dt>
			<dd title="Disponible avec le plugin compagnon">—</dd>
		</div>
		<div>
			<dt>CPU</dt>
			<dd>{running ? fmtPct(s?.cpu_percent) : '—'}</dd>
		</div>
		<div>
			<dt>RAM</dt>
			<dd>{running && s ? `${fmtMB(s.mem_used_mb)} / ${fmtMB(s.mem_limit_mb)}` : fmtMB(server.memory_mb)}</dd>
		</div>
	</dl>
	<div class="bar" title="Mémoire"><span style="width: {running ? memPct : 0}%"></span></div>

	{#if live.message && (live.status === 'error' || live.status === 'crashed')}
		<p class="msg small">{live.message}</p>
	{/if}

	{#if can('moderator')}
		<footer class="row">
			{#if running}
				<button class="small" disabled={busy && live.status !== 'starting'} onclick={() => onaction(server.id, 'stop')}>■ Arrêter</button>
				<button class="small" disabled={live.status !== 'running'} onclick={() => onaction(server.id, 'restart')}>↻ Redémarrer</button>
			{:else}
				<button class="small primary" disabled={busy} onclick={() => onaction(server.id, 'start')}>▶ Démarrer</button>
			{/if}
			<span class="spacer"></span>
			<a class="small" href="/servers/{server.id}?tab=console">Console →</a>
		</footer>
	{/if}
</article>

<style>
	.server {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
	}
	.name {
		font-weight: 600;
		font-size: 1.05rem;
		color: var(--text);
	}
	.stats {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 0.5rem;
		margin: 0.25rem 0 0;
	}
	dt {
		font-size: 0.75rem;
		color: var(--muted);
	}
	dd {
		margin: 0;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.msg {
		color: var(--red);
		margin: 0;
	}
	footer {
		margin-top: auto;
		padding-top: 0.25rem;
	}
</style>
