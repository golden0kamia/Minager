<script lang="ts">
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import { get, errorMessage } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { typeLabels } from '#lib/format.ts';
	import type { Backend, PlayersInfo, Status } from '#lib/types.ts';

	/** Vue d'ensemble du réseau : joueurs connectés au proxy et serveurs backend. */
	let { proxyId, status, backends }: { proxyId: string; status: Status; backends: Backend[] } = $props();

	let info = $state<PlayersInfo | null>(null);
	let error = $state('');

	async function load() {
		try {
			info = await get<PlayersInfo>(`/api/servers/${proxyId}/players`);
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	// Rechargement au changement de statut ou du nombre de joueurs, et toutes les 10 s.
	$effect(() => {
		void status;
		void live.servers[proxyId]?.stats?.players;
		load();
		if (status !== 'running') return;
		const t = setInterval(load, 10000);
		return () => clearInterval(t);
	});

	const online = $derived(info?.online ?? []);
	const where = $derived(info?.servers ?? {});
	const statusOf = (b: Backend): Status => live.servers[b.id]?.status ?? b.status;
	const playersOf = (b: Backend) => {
		const s = live.servers[b.id]?.stats;
		return s?.players_known ? `${s.players}/${s.players_max}` : '—';
	};
</script>

<div class="net grid">
	<section class="panel">
		<span class="label">Joueurs sur le proxy · {online.length}</span>
		{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
		{#if status !== 'running'}
			<p class="muted small">Proxy arrêté.</p>
		{:else if online.length === 0}
			<p class="muted small">Aucun joueur connecté.</p>
		{:else}
			<ul class="players">
				{#each online as p (p)}
					<li>
						<span class="led ok"></span><span class="mono">{p}</span>
						<span class="value muted">{where[p] ? `→ ${where[p]}` : 'connexion…'}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<section class="panel">
		<span class="label">Serveurs du réseau · {backends.length}</span>
		{#if backends.length === 0}
			<p class="muted small">Aucun serveur Minecraft. <a href="/servers/new">Créer un serveur</a></p>
		{:else}
			<div class="table-wrap">
				<table>
					<thead><tr><th>Serveur</th><th>Statut</th><th>Joueurs</th><th class="hide-mobile">Adresse</th></tr></thead>
					<tbody>
						{#each backends as b (b.id)}
							<tr>
								<td>
									<a href="/servers/{b.id}">{b.name}</a>
									<span class="value muted small">{typeLabels[b.type]} {b.mc_version} · {b.agent_name}</span>
								</td>
								<td><StatusBadge status={statusOf(b)} /></td>
								<td class="mono">{playersOf(b)}</td>
								<td class="mono hide-mobile">{b.address}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>
</div>

<style>
	.net {
		grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
	}
	.panel {
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-width: 0;
	}
	.panel p {
		margin: 0;
	}
	.players {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.players li {
		display: flex;
		align-items: baseline;
		gap: 8px;
	}
	td {
		white-space: nowrap;
	}
	td .small {
		display: block;
		font-size: 11px;
	}
	@media (max-width: 860px) {
		.net {
			grid-template-columns: 1fr;
		}
	}
</style>
