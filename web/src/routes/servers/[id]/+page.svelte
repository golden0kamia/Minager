<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Console from '#lib/components/Console.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import ServerHero from '#lib/components/ServerHero.svelte';
	import ServerTiles from '#lib/components/ServerTiles.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import PlayersTab from '#lib/components/tabs/PlayersTab.svelte';
	import SettingsTab from '#lib/components/tabs/SettingsTab.svelte';
	import PluginsTab from '#lib/components/tabs/PluginsTab.svelte';
	import FilesTab from '#lib/components/tabs/FilesTab.svelte';
	import BackupsTab from '#lib/components/tabs/BackupsTab.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { get, errorMessage, ApiError } from '#lib/api.ts';
	import { fmtDate } from '#lib/format.ts';
	import type { Live, Role, Server } from '#lib/types.ts';

	const id = $derived(page.params.id ?? '');
	let server = $state<Server | null>(null);
	let error = $state('');
	let notFound = $state(false);

	// Rôle minimal pour voir l'onglet (cf. docs/SPEC.md §2 ; le panel applique les mêmes règles).
	const allTabs: { id: string; label: string; role: Role }[] = [
		{ id: 'overview', label: "Vue d'ensemble", role: 'viewer' },
		{ id: 'console', label: 'Terminal', role: 'viewer' },
		{ id: 'players', label: 'Joueurs', role: 'viewer' },
		{ id: 'settings', label: 'Paramètres', role: 'admin' },
		{ id: 'plugins', label: 'Plugins / Mods', role: 'admin' },
		{ id: 'files', label: 'Fichiers', role: 'admin' },
		{ id: 'backups', label: 'Sauvegardes', role: 'viewer' }
	];
	const tabs = $derived(allTabs.filter((t) => can(t.role)));
	const requested = $derived(page.url.searchParams.get('tab') ?? 'overview');
	const tab = $derived(tabs.some((t) => t.id === requested) ? requested : 'overview');

	$effect(() => {
		const sid = id;
		get<Server>(`/api/servers/${sid}`)
			.then((s) => {
				// le proxy a sa propre page (onglet principal Velocity)
				if (s.type === 'velocity') goto('/velocity' + page.url.search, { replace: true });
				else server = s;
			})
			.catch((e) => {
				if (e instanceof ApiError && e.status === 404) notFound = true;
				else error = errorMessage(e);
			});
	});

	const lv = $derived<Live>(live.servers[id] ?? server?.live ?? { status: 'unknown' });

	function setTab(t: string) {
		const u = new URL(page.url.href);
		u.searchParams.set('tab', t);
		goto(u.pathname + u.search, { replace: true, reset: false });
	}
</script>

{#if notFound}
	<section class="panel">
		<h2>Serveur introuvable</h2>
		<a class="btn" href="/"><Icon name="arrowLeft" size={16} />Retour</a>
	</section>
{:else if !server}
	{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{:else}<p class="muted">Chargement…</p>{/if}
{:else}
	<ServerHero {server} {lv} onerror={(m) => (error = m)} />

	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
	{#if lv.message && (lv.status === 'error' || lv.status === 'crashed' || lv.status === 'unknown')}
		<p class="alert"><span class="led rec"></span><span>{lv.message}</span></p>
	{/if}

	<Tabs {tabs} {tab} label="Onglets du serveur" onselect={setTab} />

	{#if tab === 'console'}
		{#key id}<Console serverId={id} canSend={can('moderator')} />{/key}
	{:else if tab === 'players'}
		{#key id}<PlayersTab serverId={id} status={lv.status} />{/key}
	{:else if tab === 'settings'}
		{#key id}<SettingsTab {server} status={lv.status} onsaved={(s) => (server = s)} />{/key}
	{:else if tab === 'plugins'}
		{#key id}<PluginsTab {server} />{/key}
	{:else if tab === 'files'}
		{#key id}<FilesTab serverId={id} />{/key}
	{:else if tab === 'backups'}
		{#key id}<BackupsTab {server} status={lv.status} onsettings={() => setTab('settings')} />{/key}
	{:else}
		<ServerTiles serverId={id} {lv} />
		<p class="muted small note">
			Graphiques de la session en cours (5 s). L'historique 1 h / 24 h / 7 j, le TPS/MSPT et la liste des joueurs
			arrivent avec TimescaleDB et le plugin compagnon.
		</p>
		<section class="panel">
			<span class="label">Configuration</span>
			<dl class="cfg">
				<dt class="label">Identifiant</dt><dd class="value">{server.id}</dd>
				<dt class="label">Image Java</dt><dd class="value">{server.java_image || 'automatique (selon la version)'}</dd>
				<dt class="label">Options JVM</dt><dd class="value">{server.jvm_flags.length ? server.jvm_flags.join(' ') : '—'}</dd>
				<dt class="label">Redémarrage auto</dt><dd class="value">{server.auto_restart ? `oui (${server.auto_restart_max} tentatives max)` : 'non'}</dd>
				<dt class="label">Créé le</dt><dd class="value">{fmtDate(server.created_at)}</dd>
			</dl>
		</section>
	{/if}
{/if}

<style>
	.alert {
		margin: 0;
	}
	.note {
		margin: -10px 0 0;
	}
	.cfg {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 8px 17px;
		margin: 12px 0 0;
		align-items: baseline;
	}
	.cfg dt {
		font-size: 11px;
	}
	.cfg dd {
		margin: 0;
		word-break: break-all;
	}
	@media (max-width: 640px) {
		.cfg {
			grid-template-columns: 1fr;
			gap: 4px;
		}
		.cfg dd {
			margin-bottom: 7px;
		}
	}
</style>
