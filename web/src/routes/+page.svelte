<script lang="ts">
	import ServerCard from '#lib/components/ServerCard.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { get, post, errorMessage } from '#lib/api.ts';
	import { statusLabels, typeLabels } from '#lib/format.ts';
	import type { Live, Server } from '#lib/types.ts';

	let servers = $state<Server[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let fMachine = $state('');
	let fStatus = $state('');
	let fType = $state('');

	async function load() {
		try {
			servers = await get<Server[]>('/api/servers');
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
		loaded = true;
	}

	// recharge à l'ouverture et quand un serveur est créé/supprimé
	$effect(() => {
		void live.version;
		load();
	});

	const liveOf = (s: Server): Live => live.servers[s.id] ?? s.live;
	const machines = $derived([...new Set(servers.map((s) => s.agent_name))].sort());
	const filtered = $derived(
		servers.filter(
			(s) =>
				(!fMachine || s.agent_name === fMachine) &&
				(!fType || s.type === fType) &&
				(!fStatus || liveOf(s).status === fStatus)
		)
	);
	const online = $derived(servers.filter((s) => liveOf(s).status === 'running').length);

	async function action(id: string, act: string) {
		try {
			await post(`/api/servers/${id}/${act}`);
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="row head">
	<h1>Serveurs</h1>
	<span class="muted">{online}/{servers.length} en ligne</span>
	<span class="spacer"></span>
	{#if can('admin')}<a class="btn primary" href="/servers/new">+ Nouveau serveur</a>{/if}
</div>

{#if error}<div class="error">{error}</div>{/if}

{#if servers.length > 0}
	<div class="row filters">
		<select bind:value={fMachine} aria-label="Machine">
			<option value="">Toutes les machines</option>
			{#each machines as m (m)}<option value={m}>{m}</option>{/each}
		</select>
		<select bind:value={fStatus} aria-label="Statut">
			<option value="">Tous les statuts</option>
			{#each Object.entries(statusLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
		</select>
		<select bind:value={fType} aria-label="Type">
			<option value="">Tous les types</option>
			{#each Object.entries(typeLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
		</select>
	</div>
{/if}

{#if !loaded}
	<p class="muted">Chargement…</p>
{:else if servers.length === 0}
	<div class="card empty">
		<h2>Aucun serveur</h2>
		<p class="muted">
			Commencez par <a href="/admin/agents">enrôler une machine</a>, puis
			{#if can('admin')}<a href="/servers/new">créez un serveur</a>{:else}demandez à un administrateur de créer un serveur{/if}.
		</p>
	</div>
{:else}
	<div class="grid">
		{#each filtered as s (s.id)}
			<ServerCard server={s} live={liveOf(s)} onaction={action} />
		{:else}
			<p class="muted">Aucun serveur ne correspond aux filtres.</p>
		{/each}
	</div>
{/if}

<style>
	.head {
		margin-bottom: 1rem;
	}
	.head h1 {
		margin: 0;
	}
	.filters {
		margin-bottom: 1rem;
	}
	.filters select {
		width: auto;
		min-width: 170px;
	}
	.empty {
		text-align: center;
		padding: 2rem;
	}
	@media (max-width: 640px) {
		.filters select {
			flex: 1 1 100%;
		}
	}
</style>
