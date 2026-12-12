<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Console from '#lib/components/Console.svelte';
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import Sparkline from '#lib/components/Sparkline.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { get, post, del, errorMessage, ApiError } from '#lib/api.ts';
	import { fmtBytes, fmtDate, fmtMB, fmtPct, typeLabels } from '#lib/format.ts';
	import type { Live, Server } from '#lib/types.ts';

	const id = $derived(page.params.id ?? '');
	let server = $state<Server | null>(null);
	let error = $state('');
	let notFound = $state(false);
	let pending = $state('');

	const tabs = [
		{ id: 'overview', label: "Vue d'ensemble", ready: true },
		{ id: 'console', label: 'Terminal', ready: true },
		{ id: 'players', label: 'Joueurs', ready: false },
		{ id: 'settings', label: 'Paramètres', ready: false },
		{ id: 'plugins', label: 'Plugins / Mods', ready: false },
		{ id: 'files', label: 'Fichiers', ready: false },
		{ id: 'backups', label: 'Sauvegardes', ready: false }
	];
	const tab = $derived(page.url.searchParams.get('tab') ?? 'overview');

	$effect(() => {
		const sid = id;
		get<Server>(`/api/servers/${sid}`)
			.then((s) => (server = s))
			.catch((e) => {
				if (e instanceof ApiError && e.status === 404) notFound = true;
				else error = errorMessage(e);
			});
	});

	const lv = $derived<Live>(live.servers[id] ?? server?.live ?? { status: 'unknown' });
	const st = $derived(lv.stats);
	const running = $derived(lv.status === 'running' || lv.status === 'starting');
	const hist = $derived(live.history[id] ?? []);
	const busy = $derived(['installing', 'starting', 'stopping', 'unknown'].includes(lv.status) || !!pending);

	function setTab(t: string) {
		const u = new URL(page.url.href);
		u.searchParams.set('tab', t);
		goto(u.pathname + u.search, { replace: true, reset: false });
	}

	async function act(a: string) {
		if (a === 'kill' && !confirm('Tuer le processus sans sauvegarde ?')) return;
		pending = a;
		error = '';
		try {
			await post(`/api/servers/${id}/${a}`);
		} catch (e) {
			error = errorMessage(e);
		} finally {
			pending = '';
		}
	}

	async function remove() {
		if (!server) return;
		const typed = prompt(
			`Supprimer « ${server.name} » ? Le conteneur est supprimé et les données sont déplacées dans le dossier .deleted de la machine.\n\nTapez le nom du serveur pour confirmer :`
		);
		if (typed !== server.name) return;
		try {
			await del(`/api/servers/${id}`);
			await goto('/');
		} catch (e) {
			const msg = errorMessage(e);
			if (confirm(`${msg}\n\nSupprimer uniquement l'enregistrement dans le panel ?`)) {
				try {
					await del(`/api/servers/${id}?force=true`);
					await goto('/');
				} catch (e2) {
					error = errorMessage(e2);
				}
			}
		}
	}
</script>

{#if notFound}
	<div class="card"><h2>Serveur introuvable</h2><a href="/">← Retour</a></div>
{:else if !server}
	{#if error}<div class="error">{error}</div>{:else}<p class="muted">Chargement…</p>{/if}
{:else}
	<header class="row head">
		<div>
			<div class="row">
				<h1>{server.name}</h1>
				<StatusBadge status={lv.status} title={lv.message} />
			</div>
			<div class="muted small">
				{typeLabels[server.type]} {server.mc_version} · {server.agent_name} · port {server.port} · {fmtMB(server.memory_mb)}
			</div>
		</div>
		<span class="spacer"></span>
		{#if can('moderator')}
			<div class="row">
				{#if running}
					<button onclick={() => act('stop')} disabled={busy && lv.status !== 'starting'}>■ Arrêter</button>
					<button onclick={() => act('restart')} disabled={lv.status !== 'running' || !!pending}>↻ Redémarrer</button>
					<button class="danger" onclick={() => act('kill')} disabled={!!pending}>Tuer</button>
				{:else}
					<button class="primary" onclick={() => act('start')} disabled={busy}>▶ Démarrer</button>
				{/if}
				{#if can('admin')}<button class="danger" onclick={remove}>Supprimer</button>{/if}
			</div>
		{/if}
	</header>

	{#if error}<div class="error">{error}</div>{/if}
	{#if lv.message && (lv.status === 'error' || lv.status === 'crashed' || lv.status === 'unknown')}
		<div class="error">{lv.message}</div>
	{/if}

	<nav class="tabs hide-mobile">
		{#each tabs as t (t.id)}
			<button class:active={tab === t.id} disabled={!t.ready} title={t.ready ? '' : 'Prochain jalon'} onclick={() => setTab(t.id)}>
				{t.label}
			</button>
		{/each}
	</nav>
	<select class="tabs-mobile" value={tab} onchange={(e) => setTab(e.currentTarget.value)} aria-label="Onglet">
		{#each tabs as t (t.id)}<option value={t.id} disabled={!t.ready}>{t.label}{t.ready ? '' : ' (à venir)'}</option>{/each}
	</select>

	{#if tab === 'console'}
		{#key id}<Console serverId={id} canSend={can('moderator')} />{/key}
	{:else}
		<div class="grid tiles">
			<div class="card">
				<div class="muted small">CPU</div>
				<div class="big">{running ? fmtPct(st?.cpu_percent) : '—'}</div>
				<Sparkline values={hist.map((h) => h.cpu)} />
			</div>
			<div class="card">
				<div class="muted small">RAM</div>
				<div class="big">{running && st ? `${fmtMB(st.mem_used_mb)} / ${fmtMB(st.mem_limit_mb)}` : '—'}</div>
				<Sparkline values={hist.map((h) => h.mem)} max={st?.mem_limit_mb} color="var(--blue)" />
			</div>
			<div class="card">
				<div class="muted small">Joueurs</div>
				<div class="big">{st?.players_known ? `${st.players}/${st.players_max}` : '—'}</div>
				<Sparkline values={hist.map((h) => h.players)} color="var(--yellow)" />
			</div>
			<div class="card">
				<div class="muted small">Disque · Réseau</div>
				<div class="big">{st ? fmtMB(st.disk_used_mb) : '—'}</div>
				<div class="small muted">↓ {fmtBytes(st?.net_rx_bytes)} · ↑ {fmtBytes(st?.net_tx_bytes)}</div>
			</div>
		</div>
		<p class="muted small">
			Graphiques de la session en cours (5 s). L'historique 1 h / 24 h / 7 j, le TPS/MSPT et la liste des joueurs
			arrivent avec TimescaleDB et le plugin compagnon.
		</p>
		<div class="card">
			<h2>Configuration</h2>
			<dl class="cfg">
				<dt>Identifiant</dt><dd class="mono small">{server.id}</dd>
				<dt>Image Java</dt><dd class="mono small">{server.java_image || 'automatique (selon la version)'}</dd>
				<dt>Options JVM</dt><dd class="mono small">{server.jvm_flags.length ? server.jvm_flags.join(' ') : '—'}</dd>
				<dt>Créé le</dt><dd>{fmtDate(server.created_at)}</dd>
			</dl>
		</div>
	{/if}
{/if}

<style>
	.head {
		margin-bottom: 1rem;
		align-items: flex-start;
	}
	.head h1 {
		margin: 0;
	}
	.tabs {
		display: flex;
		gap: 0.25rem;
		border-bottom: 1px solid var(--border);
		margin-bottom: 1rem;
		overflow-x: auto;
	}
	.tabs button {
		border: 0;
		border-bottom: 2px solid transparent;
		border-radius: 0;
		background: none;
		color: var(--muted);
		white-space: nowrap;
	}
	.tabs button.active {
		color: var(--text);
		border-bottom-color: var(--accent);
	}
	.tabs-mobile {
		display: none;
		margin-bottom: 1rem;
	}
	@media (max-width: 640px) {
		.tabs-mobile {
			display: block;
		}
	}
	.tiles {
		grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
		margin-bottom: 0.75rem;
	}
	.big {
		font-size: 1.35rem;
		font-weight: 600;
		margin-bottom: 0.4rem;
		font-variant-numeric: tabular-nums;
	}
	.cfg {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 0.4rem 1rem;
		margin: 0;
	}
	.cfg dt {
		color: var(--muted);
	}
	.cfg dd {
		margin: 0;
		word-break: break-all;
	}
</style>
