<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { get, post, put, errorMessage } from '#lib/api.ts';
	import type { Backend, ForwardingMode, ForwardingResult, Status, VelocityConfig } from '#lib/types.ts';

	/** Onglet Configuration du proxy : velocity.toml et forwarding des backends. */
	let { backends, status }: { backends: Backend[]; status: Status } = $props();

	type Row = { key: number; name: string; address: string; try: boolean };
	type Forced = { key: number; host: string; servers: string };

	let cfg = $state<VelocityConfig | null>(null);
	let rows = $state<Row[]>([]);
	let forced = $state<Forced[]>([]);
	let error = $state('');
	let info = $state('');
	let saving = $state(false);
	let dirty = $state(false);
	let nextKey = 0;

	let fwdBusy = $state(false);
	let fwdError = $state('');
	let fwdResults = $state<ForwardingResult[] | null>(null);

	const modes: Record<ForwardingMode, string> = {
		modern: 'Moderne (recommandé, 1.13+)',
		legacy: 'Legacy (BungeeCord)',
		bungeeguard: 'BungeeGuard',
		none: 'Aucun'
	};
	const pings: Record<VelocityConfig['ping_passthrough'], string> = {
		disabled: 'Désactivé (MOTD du proxy)',
		mods: 'Liste des mods',
		description: 'Description et mods',
		all: 'Réponse complète du backend'
	};

	let orig: VelocityConfig | null = null; // dernière version enregistrée (Annuler)

	function fill(c: VelocityConfig) {
		orig = JSON.parse(JSON.stringify(c));
		cfg = JSON.parse(JSON.stringify(c));
		c = orig!;
		// try d'abord (dans l'ordre), puis les autres serveurs
		const order = [...c.try, ...c.servers.map((s) => s.name).filter((n) => !c.try.includes(n))];
		rows = order
			.map((n) => c.servers.find((s) => s.name === n))
			.filter((s) => !!s)
			.map((s) => ({ key: nextKey++, name: s.name, address: s.address, try: c.try.includes(s.name) }));
		forced = c.forced_hosts.map((f) => ({ key: nextKey++, host: f.host, servers: f.servers.join(', ') }));
		dirty = false;
	}

	async function load() {
		try {
			fill(await get<VelocityConfig>('/api/velocity/config'));
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		load();
	});

	const touch = () => {
		dirty = true;
		info = '';
	};

	const missing = $derived(
		backends.filter((b) => !rows.some((r) => r.address === b.address || r.name.toLowerCase() === b.proxy_name))
	);

	function addMinager() {
		const used = new Set(rows.map((r) => r.name.toLowerCase()));
		for (const b of missing) {
			let n = b.proxy_name;
			for (let i = 2; used.has(n); i++) n = `${b.proxy_name}-${i}`;
			used.add(n);
			rows.push({ key: nextKey++, name: n, address: b.address, try: false });
		}
		if (rows.length && !rows.some((r) => r.try)) rows[0].try = true;
		touch();
	}

	function move(i: number, d: number) {
		const j = i + d;
		if (j < 0 || j >= rows.length) return;
		[rows[i], rows[j]] = [rows[j], rows[i]];
		touch();
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!cfg) return;
		saving = true;
		error = info = '';
		try {
			const body = {
				...cfg,
				servers: rows.map((r) => ({ name: r.name.trim(), address: r.address.trim() })),
				try: rows.filter((r) => r.try).map((r) => r.name.trim()),
				forced_hosts: forced
					.filter((f) => f.host.trim())
					.map((f) => ({
						host: f.host.trim(),
						servers: f.servers
							.split(',')
							.map((s) => s.trim())
							.filter(Boolean)
					}))
			};
			const out = await put<VelocityConfig>('/api/velocity/config', body);
			fill(out);
			info = out.reloaded
				? 'Enregistré et rechargé à chaud (velocity reload).'
				: status === 'running'
					? 'Enregistré. Le rechargement a échoué : redémarrer le proxy.'
					: 'Enregistré — pris en compte au prochain démarrage.';
		} catch (err) {
			error = errorMessage(err);
		} finally {
			saving = false;
		}
	}

	async function forwarding(enabled: boolean) {
		if (!enabled && !confirm('Désactiver le forwarding Velocity sur tous les serveurs ?')) return;
		fwdBusy = true;
		fwdError = '';
		fwdResults = null;
		try {
			fwdResults = await post<ForwardingResult[]>('/api/velocity/forwarding', { enabled });
		} catch (e) {
			fwdError = errorMessage(e);
		} finally {
			fwdBusy = false;
		}
	}
</script>

{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
{#if info}<p class="alert" role="status"><span class="led ok"></span><span>{info}</span></p>{/if}

{#if cfg}
	<form class="form" onsubmit={save} oninput={touch}>
		<section class="panel stack">
			<div class="row between">
				<span class="label">Général</span>
				<button type="button" class="round sm" aria-label="Recharger" title="Recharger" onclick={load}><Icon name="refresh" size={16} /></button>
			</div>
			<div class="cols">
				<div class="field wide">
					<label for="vc-motd">MOTD (MiniMessage)</label>
					<input id="vc-motd" bind:value={cfg.motd} maxlength="1024" />
				</div>
				<div class="field">
					<label for="vc-max">Joueurs max affichés</label>
					<input id="vc-max" class="mono" type="number" min="0" max="1000000" bind:value={cfg.show_max_players} />
				</div>
				<div class="field">
					<label for="vc-bind">Écoute</label>
					<input id="vc-bind" class="mono" value={cfg.bind} readonly />
					<p class="muted small hint">Géré par Minager (port du proxy).</p>
				</div>
				<div class="field">
					<label for="vc-fwd">Forwarding des joueurs</label>
					<select id="vc-fwd" bind:value={cfg.forwarding_mode} onchange={touch}>
						{#each Object.entries(modes) as [k, l] (k)}<option value={k}>{l}</option>{/each}
					</select>
				</div>
				<div class="field">
					<label for="vc-ping">Ping passthrough</label>
					<select id="vc-ping" bind:value={cfg.ping_passthrough} onchange={touch}>
						{#each Object.entries(pings) as [k, l] (k)}<option value={k}>{l}</option>{/each}
					</select>
				</div>
			</div>
			<Switch id="vc-online" bind:checked={cfg.online_mode} onchange={touch}>Authentification Mojang (online-mode)</Switch>
			{#if !cfg.online_mode}
				<p class="small warn"><span class="led mustard"></span>Sans online-mode, n'importe qui peut se connecter sous n'importe quel pseudo.</p>
			{/if}
		</section>

		<section class="panel stack">
			<div class="row between">
				<span class="label">Serveurs · {rows.length}</span>
				<span class="row">
					<button type="button" class="compact" disabled={missing.length === 0} onclick={addMinager}>
						<Icon name="plus" size={14} />Serveurs Minager{missing.length ? ` (${missing.length})` : ''}
					</button>
					<button
						type="button"
						class="compact"
						onclick={() => {
							rows.push({ key: nextKey++, name: '', address: '', try: rows.length === 0 });
							touch();
						}}><Icon name="plus" size={14} />Ligne</button
					>
				</span>
			</div>
			{#if rows.length === 0}
				<p class="muted small">Aucun serveur déclaré : les joueurs ne peuvent rejoindre aucun serveur.</p>
			{:else}
				<div class="table-wrap">
					<table>
						<thead>
							<tr><th>Nom</th><th>Adresse (hôte:port)</th><th>Try</th><th><span class="sr-only">Actions</span></th></tr>
						</thead>
						<tbody>
							{#each rows as r, i (r.key)}
								<tr>
									<td><input class="mono" aria-label="Nom du serveur" bind:value={r.name} maxlength="32" required /></td>
									<td><input class="mono" aria-label="Adresse de {r.name || 'ce serveur'}" bind:value={r.address} required placeholder="10.0.0.10:25566" /></td>
									<td class="center">
										<input type="checkbox" aria-label="{r.name || 'Ce serveur'} dans la liste try" bind:checked={r.try} onchange={touch} />
									</td>
									<td class="actions">
										<button type="button" class="round sm" aria-label="Monter {r.name}" disabled={i === 0} onclick={() => move(i, -1)}><Icon name="arrowUp" size={14} /></button>
										<button
											type="button"
											class="round sm"
											aria-label="Supprimer {r.name}"
											onclick={() => {
												rows.splice(i, 1);
												touch();
											}}><span class="icon-danger"><Icon name="trash" size={14} /></span></button
										>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<p class="muted small">
					<strong>Try</strong> : serveurs essayés dans l'ordre de la liste à la connexion (ou après une expulsion). Les
					adresses suggérées utilisent l'IP de publication des machines (<code>MINAGER_BIND_ADDR</code>).
				</p>
			{/if}
		</section>

		<section class="panel stack">
			<div class="row between">
				<span class="label">Hôtes forcés · {forced.length}</span>
				<button
					type="button"
					class="compact"
					onclick={() => {
						forced.push({ key: nextKey++, host: '', servers: rows[0]?.name ?? '' });
						touch();
					}}><Icon name="plus" size={14} />Hôte</button
				>
			</div>
			{#if forced.length === 0}
				<p class="muted small">Un hôte forcé envoie les joueurs d'un nom de domaine (ex. <code>survie.exemple.ch</code>) vers des serveurs précis.</p>
			{:else}
				<div class="table-wrap">
					<table>
						<thead><tr><th>Nom d'hôte</th><th>Serveurs (séparés par des virgules)</th><th><span class="sr-only">Actions</span></th></tr></thead>
						<tbody>
							{#each forced as f, i (f.key)}
								<tr>
									<td><input class="mono" aria-label="Nom d'hôte" bind:value={f.host} required placeholder="survie.exemple.ch" /></td>
									<td><input class="mono" aria-label="Serveurs de {f.host || 'cet hôte'}" bind:value={f.servers} required /></td>
									<td class="actions">
										<button
											type="button"
											class="round sm"
											aria-label="Supprimer {f.host}"
											onclick={() => {
												forced.splice(i, 1);
												touch();
											}}><span class="icon-danger"><Icon name="trash" size={14} /></span></button
										>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</section>

		<div class="row">
			<button class="primary" type="submit" disabled={saving || !dirty}><Icon name="save" size={16} />{saving ? 'Enregistrement…' : 'Enregistrer'}</button>
			{#if dirty}<button type="button" onclick={() => orig && fill(orig)}>Annuler</button>{/if}
		</div>
	</form>

	<section class="panel stack">
		<span class="label">Forwarding sur les serveurs</span>
		{#if cfg.forwarding_mode === 'modern'}
			<p class="small">
				Le forwarding moderne transmet l'UUID et l'IP des joueurs aux serveurs, signés avec le secret du proxy
				{cfg.secret_set ? '' : '(forwarding.secret absent !)'}. Chaque serveur doit être configuré avec ce secret :
				<code>config/paper-global.yml</code> pour Paper / Purpur, mod <strong>FabricProxy-Lite</strong> pour Fabric.
				Effectif au prochain redémarrage de chaque serveur.
			</p>
			<div class="row">
				<button type="button" class="primary compact" disabled={fwdBusy || backends.length === 0} onclick={() => forwarding(true)}>
					<Icon name="shield" size={14} />{fwdBusy ? 'Configuration…' : 'Configurer tous les serveurs'}
				</button>
				<button type="button" class="compact" disabled={fwdBusy || backends.length === 0} onclick={() => forwarding(false)}>Désactiver</button>
			</div>
		{:else}
			<p class="muted small">
				Mode « {modes[cfg.forwarding_mode]} » : la configuration automatique des serveurs n'est proposée que pour le
				forwarding moderne.
			</p>
		{/if}
		{#if fwdError}<p class="alert" role="alert"><span class="led rec"></span><span>{fwdError}</span></p>{/if}
		{#if fwdResults}
			<ul class="results">
				{#each fwdResults as r (r.id)}
					<li>
						<span class="led {r.error ? 'rec' : 'ok'}"></span>
						<span>{r.name}</span>
						<span class="value muted small">{r.error ?? [r.file, r.note].filter(Boolean).join(' — ')}</span>
					</li>
				{:else}
					<li class="muted small">Aucun serveur.</li>
				{/each}
			</ul>
		{/if}
	</section>
{:else if !error}
	<p class="muted">Chargement…</p>
{/if}

<style>
	.form {
		display: flex;
		flex-direction: column;
		gap: var(--gap, 17px);
	}
	.stack {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.stack p,
	.alert,
	.field {
		margin: 0;
	}
	.between {
		justify-content: space-between;
	}
	.cols {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 240px), 1fr));
		gap: 12px 17px;
	}
	.wide {
		grid-column: 1 / -1;
	}
	.hint {
		margin: 6px 0 0;
	}
	.warn {
		display: flex;
		gap: 8px;
		align-items: baseline;
	}
	td {
		white-space: nowrap;
	}
	td input:not([type='checkbox']) {
		min-width: 160px;
		width: 100%;
	}
	.center {
		text-align: center;
	}
	.actions {
		display: flex;
		gap: 6px;
		justify-content: flex-end;
	}
	.results {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.results li {
		display: flex;
		gap: 8px;
		align-items: baseline;
	}
</style>
