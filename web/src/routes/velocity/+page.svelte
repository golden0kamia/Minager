<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Console from '#lib/components/Console.svelte';
	import ServerHero from '#lib/components/ServerHero.svelte';
	import ServerTiles from '#lib/components/ServerTiles.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import SettingsTab from '#lib/components/tabs/SettingsTab.svelte';
	import PluginsTab from '#lib/components/tabs/PluginsTab.svelte';
	import FilesTab from '#lib/components/tabs/FilesTab.svelte';
	import BackupsTab from '#lib/components/tabs/BackupsTab.svelte';
	import VelocityCreate from '#lib/components/velocity/VelocityCreate.svelte';
	import VelocityConfigTab from '#lib/components/velocity/VelocityConfigTab.svelte';
	import VelocityNetwork from '#lib/components/velocity/VelocityNetwork.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { get, errorMessage } from '#lib/api.ts';
	import type { Live, Role, VelocityInfo } from '#lib/types.ts';

	let info = $state<VelocityInfo | null>(null);
	let error = $state('');

	async function load() {
		try {
			info = await get<VelocityInfo>('/api/velocity');
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}
	// rechargé quand un serveur est créé / supprimé
	$effect(() => {
		void live.version;
		load();
	});

	const server = $derived(info?.server ?? null);
	const lv = $derived<Live>(server ? (live.servers[server.id] ?? server.live) : { status: 'unknown' });

	const allTabs: { id: string; label: string; role: Role }[] = [
		{ id: 'overview', label: "Vue d'ensemble", role: 'viewer' },
		{ id: 'console', label: 'Terminal', role: 'viewer' },
		{ id: 'config', label: 'Configuration', role: 'admin' },
		{ id: 'settings', label: 'Paramètres', role: 'admin' },
		{ id: 'plugins', label: 'Plugins', role: 'admin' },
		{ id: 'files', label: 'Fichiers', role: 'admin' },
		{ id: 'backups', label: 'Sauvegardes', role: 'viewer' }
	];
	const tabs = $derived(allTabs.filter((t) => can(t.role)));
	const requested = $derived(page.url.searchParams.get('tab') ?? 'overview');
	const tab = $derived(tabs.some((t) => t.id === requested) ? requested : 'overview');

	function setTab(t: string) {
		const u = new URL(page.url.href);
		u.searchParams.set('tab', t);
		goto(u.pathname + u.search, { replace: true, reset: false });
	}
</script>

{#if !info}
	{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{:else}<p class="muted">Chargement…</p>{/if}
{:else if !server}
	<div class="page-head">
		<div>
			<span class="label">Proxy</span>
			<h1>Velocity</h1>
		</div>
	</div>
	<section class="panel intro">
		<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
		<p>
			Velocity est le point d'entrée du réseau : seul service exposé à Internet, il authentifie les joueurs et les
			répartit entre les serveurs Minecraft, qui restent sur le réseau privé.
		</p>
		{#if !can('admin')}
			<p class="muted">Aucun proxy installé. Demandez à un administrateur de l'installer.</p>
		{/if}
	</section>
	{#if can('admin')}
		<VelocityCreate
			oncreated={async () => {
				await load();
				setTab('console');
			}}
		/>
	{/if}
{:else}
	<ServerHero {server} {lv} onerror={(m) => (error = m)} />

	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
	{#if lv.message && (lv.status === 'error' || lv.status === 'crashed' || lv.status === 'unknown')}
		<p class="alert"><span class="led rec"></span><span>{lv.message}</span></p>
	{/if}

	<Tabs {tabs} {tab} label="Onglets du proxy" onselect={setTab} />

	{#if tab === 'console'}
		{#key server.id}<Console serverId={server.id} canSend={can('moderator')} />{/key}
	{:else if tab === 'config'}
		<VelocityConfigTab backends={info.backends} status={lv.status} />
	{:else if tab === 'settings'}
		{#key server.id}<SettingsTab {server} status={lv.status} onsaved={(s) => info && (info.server = s)} />{/key}
	{:else if tab === 'plugins'}
		{#key server.id}<PluginsTab {server} />{/key}
	{:else if tab === 'files'}
		{#key server.id}<FilesTab serverId={server.id} />{/key}
	{:else if tab === 'backups'}
		{#key server.id}<BackupsTab {server} status={lv.status} onsettings={() => setTab('settings')} />{/key}
	{:else}
		<ServerTiles serverId={server.id} {lv} />
		<VelocityNetwork proxyId={server.id} status={lv.status} backends={info.backends} />
	{/if}
{/if}

<style>
	.alert {
		margin: 0;
	}
	.page-head .label {
		margin-bottom: 6px;
	}
	.intro {
		display: flex;
		flex-direction: column;
		gap: 10px;
		max-width: 820px;
	}
	.intro p {
		margin: 0;
	}
</style>
