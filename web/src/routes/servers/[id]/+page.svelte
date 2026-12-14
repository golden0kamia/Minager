<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Console from '#lib/components/Console.svelte';
	import StatusBadge from '#lib/components/StatusBadge.svelte';
	import Sparkline from '#lib/components/Sparkline.svelte';
	import Icon from '#lib/components/Icon.svelte';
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
	const memPct = $derived(st && st.mem_limit_mb ? Math.min(100, (100 * st.mem_used_mb) / st.mem_limit_mb) : 0);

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
	<section class="panel">
		<h2>Serveur introuvable</h2>
		<a class="btn" href="/"><Icon name="arrowLeft" size={18} />Retour</a>
	</section>
{:else if !server}
	{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{:else}<p class="muted">Chargement…</p>{/if}
{:else}
	<section class="panel hero">
		<div class="info">
			<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
			<span class="label">{typeLabels[server.type]} {server.mc_version}</span>
			<h1>{server.name}</h1>
			<StatusBadge status={lv.status} title={lv.message} />
			<p class="value muted meta">
				{server.agent_name} · port {server.port} · heap {fmtMB(server.memory_mb)}
			</p>
		</div>
		{#if can('moderator')}
			<div class="controls" role="group" aria-label="Commandes du serveur">
				<div class="control">
					<button
						class="round main"
						class:on={running}
						aria-label={running ? 'Arrêter le serveur' : 'Démarrer le serveur'}
						disabled={running ? busy && lv.status !== 'starting' : busy}
						onclick={() => act(running ? 'stop' : 'start')}
					>
						<Icon name="power" size={26} />
					</button>
					<span class="label" aria-hidden="true">{running ? 'Arrêter' : 'Démarrer'}</span>
				</div>
				<div class="control">
					<button
						class="round"
						aria-label="Redémarrer"
						disabled={lv.status !== 'running' || !!pending}
						onclick={() => act('restart')}
					>
						<Icon name="restart" />
					</button>
					<span class="label" aria-hidden="true">Redém.</span>
				</div>
				{#if running}
					<div class="control">
						<button class="round" aria-label="Tuer le processus" disabled={!!pending} onclick={() => act('kill')}>
							<span class="icon-danger"><Icon name="zap" /></span>
						</button>
						<span class="label" aria-hidden="true">Tuer</span>
					</div>
				{/if}
				{#if can('admin')}
					<div class="control">
						<button class="round" aria-label="Supprimer le serveur" onclick={remove}>
							<span class="icon-danger"><Icon name="trash" /></span>
						</button>
						<span class="label" aria-hidden="true">Suppr.</span>
					</div>
				{/if}
			</div>
		{/if}
	</section>

	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
	{#if lv.message && (lv.status === 'error' || lv.status === 'crashed' || lv.status === 'unknown')}
		<p class="alert"><span class="led rec"></span><span>{lv.message}</span></p>
	{/if}

	<div class="tabs hide-mobile" role="group" aria-label="Onglets du serveur">
		{#each tabs as t (t.id)}
			<button
				aria-pressed={tab === t.id}
				disabled={!t.ready}
				title={t.ready ? '' : 'Prochain jalon'}
				onclick={() => setTab(t.id)}
			>
				{#if tab === t.id}<span class="led teal"></span>{/if}{t.label}
			</button>
		{/each}
	</div>
	<div class="tabs-mobile">
		<label for="tab-select">Onglet</label>
		<select id="tab-select" value={tab} onchange={(e) => setTab(e.currentTarget.value)}>
			{#each tabs as t (t.id)}<option value={t.id} disabled={!t.ready}>{t.label}{t.ready ? '' : ' (à venir)'}</option>{/each}
		</select>
	</div>

	{#if tab === 'console'}
		{#key id}<Console serverId={id} canSend={can('moderator')} />{/key}
	{:else}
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
				<dt class="label">Créé le</dt><dd class="value">{fmtDate(server.created_at)}</dd>
			</dl>
		</section>
	{/if}
{/if}

<style>
	.hero {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 28px 40px;
	}
	.info {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 10px;
		min-width: 0;
	}
	.info .stripes {
		margin-bottom: 6px;
	}
	.info h1 {
		overflow-wrap: anywhere;
	}
	.meta {
		margin: 0;
	}
	.alert {
		margin: 0;
	}
	.tabs {
		display: flex;
		flex-wrap: wrap;
		gap: 16px;
		margin-top: -8px;
	}
	.tabs-mobile {
		display: none;
	}
	@media (max-width: 640px) {
		.tabs-mobile {
			display: block;
		}
		.hero .controls {
			width: 100%;
			justify-content: space-between;
			gap: 12px;
		}
	}
	.tiles {
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	.tile .screen {
		display: flex;
		flex-direction: column;
		gap: 12px;
		flex: 1;
	}
	.big {
		font-family: var(--mono);
		font-size: 24px;
		line-height: 1.15;
		color: var(--mustard);
	}
	.io {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 6px 16px;
		align-items: baseline;
		margin-top: auto;
	}
	.io .label {
		font-size: 11px;
	}
	.io .value {
		text-align: right;
	}
	.note {
		margin: -16px 0 0;
	}
	.cfg {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: 14px 28px;
		margin: 20px 0 0;
		align-items: baseline;
	}
	.cfg dt {
		font-size: 12px;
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
			margin-bottom: 12px;
		}
	}
</style>
