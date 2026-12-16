<script lang="ts">
	import ServerCard from '#lib/components/ServerCard.svelte';
	import Icon from '#lib/components/Icon.svelte';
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
	// le proxy Velocity en tête, puis les serveurs par nom (ordre de l'API)
	const filtered = $derived(
		servers
			.filter(
				(s) =>
					(!fMachine || s.agent_name === fMachine) &&
					(!fType || s.type === fType) &&
					(!fStatus || liveOf(s).status === fStatus)
			)
			.sort((a, b) => Number(b.type === 'velocity') - Number(a.type === 'velocity'))
	);
	const online = $derived(servers.filter((s) => liveOf(s).status === 'running').length);
	const pad = (n: number) => String(n).padStart(2, '0');

	async function action(id: string, act: string) {
		try {
			await post(`/api/servers/${id}/${act}`);
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="page-head">
	<div>
		<span class="label">Tableau de bord</span>
		<h1>Serveurs</h1>
	</div>
	<div class="screen counter" aria-label="{online} serveurs en ligne sur {servers.length}">
		<span class="led {online ? 'ok' : ''}"></span>
		<span class="digits">{pad(online)}<span class="sep">/</span>{pad(servers.length)}</span>
		<span class="label">En ligne</span>
	</div>
	<span class="spacer"></span>
	{#if can('admin')}<a class="btn primary" href="/servers/new"><Icon name="plus" size={16} />Nouveau serveur</a>{/if}
</div>

{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{/if}

{#if servers.length > 0}
	<div class="filters">
		<div>
			<label for="f-machine">Machine</label>
			<select id="f-machine" bind:value={fMachine}>
				<option value="">Toutes</option>
				{#each machines as m (m)}<option value={m}>{m}</option>{/each}
			</select>
		</div>
		<div>
			<label for="f-status">Statut</label>
			<select id="f-status" bind:value={fStatus}>
				<option value="">Tous</option>
				{#each Object.entries(statusLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
			</select>
		</div>
		<div>
			<label for="f-type">Type</label>
			<select id="f-type" bind:value={fType}>
				<option value="">Tous</option>
				{#each Object.entries(typeLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
			</select>
		</div>
	</div>
{/if}

{#if !loaded}
	<p class="muted">Chargement…</p>
{:else if servers.length === 0}
	<section class="panel empty">
		<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
		<h2>Aucun serveur</h2>
		<p class="muted">
			Commencez par <a href="/admin/agents">enrôler une machine</a>, puis
			{#if can('admin')}<a href="/servers/new">créez un serveur</a>{:else}demandez à un administrateur de créer un serveur{/if}.
		</p>
	</section>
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
	.page-head .label {
		margin-bottom: 6px;
	}
	.counter {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		padding: 7px 12px;
	}
	.digits {
		font-family: var(--mono);
		font-size: 22px;
		line-height: 1;
		color: var(--mustard);
		letter-spacing: 0.06em;
	}
	.sep {
		color: var(--scr-muted);
		margin: 0 2px;
	}
	.counter .label {
		font-size: 11px;
	}
	.alert {
		margin: 0;
	}
	.filters {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 240px));
		gap: 14px;
	}
	.empty {
		display: flex;
		flex-direction: column;
		align-items: center;
		text-align: center;
		gap: 10px;
		padding: 34px 17px;
	}
	.empty h2 {
		margin: 0;
	}
	@media (max-width: 640px) {
		.filters {
			grid-template-columns: 1fr;
			gap: 10px;
		}
	}
</style>
