<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { get, post, errorMessage } from '#lib/api.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { fmtDate } from '#lib/format.ts';
	import type { PlayersInfo, Status } from '#lib/types.ts';

	let { serverId, status }: { serverId: string; status: Status } = $props();

	let info = $state<PlayersInfo | null>(null);
	let error = $state('');
	let busy = $state(false);
	let target = $state('');
	let reason = $state('');
	let action = $state('whitelist.add');
	let ip = $state('');
	let ipReason = $state('');
	let whitelistOn = $state(false);

	const running = $derived(status === 'running');
	const canAct = $derived(can('moderator') && running);

	const addActions: Record<string, string> = {
		'whitelist.add': 'Ajouter à la whitelist',
		op: 'Nommer opérateur',
		ban: 'Bannir',
		kick: 'Expulser'
	};

	async function load() {
		try {
			info = await get<PlayersInfo>(`/api/servers/${serverId}/players`);
			whitelistOn = info.whitelist_enabled;
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	// Rechargement au changement de statut, puis toutes les 10 s quand il tourne.
	$effect(() => {
		void status;
		load();
		if (status !== 'running') return;
		const t = setInterval(load, 10000);
		return () => clearInterval(t);
	});

	async function act(a: string, t = '', r = '') {
		busy = true;
		error = '';
		try {
			await post(`/api/servers/${serverId}/players`, { action: a, target: t, reason: r });
			// les listes JSON sont réécrites par le serveur juste après la commande
			setTimeout(load, 800);
			return true;
		} catch (e) {
			error = errorMessage(e);
			return false;
		} finally {
			busy = false;
		}
	}

	async function submitAdd(e: SubmitEvent) {
		e.preventDefault();
		const needsReason = action === 'ban' || action === 'kick';
		if (await act(action, target.trim(), needsReason ? reason : '')) {
			target = '';
			reason = '';
		}
	}

	async function submitIP(e: SubmitEvent) {
		e.preventDefault();
		if (await act('ban-ip', ip.trim(), ipReason)) {
			ip = '';
			ipReason = '';
		}
	}

	async function toggleWhitelist(on: boolean) {
		if (!(await act(on ? 'whitelist.on' : 'whitelist.off'))) whitelistOn = !on;
	}

	function confirmAct(msg: string, a: string, t: string) {
		if (confirm(msg)) act(a, t);
	}
</script>

{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
{#if can('moderator') && !running}
	<p class="alert"><span class="led mustard"></span><span>Le serveur doit être démarré pour modifier les listes (les commandes passent par la console).</span></p>
{/if}

{#if info}
	<div class="cols">
		<section class="panel">
			<div class="head">
				<span class="label">Connectés · {info.online.length}</span>
				<button class="round sm" aria-label="Actualiser" title="Actualiser" onclick={load}><Icon name="refresh" size={16} /></button>
			</div>
			{#if info.online.length === 0}
				<p class="muted small empty">{running ? 'Aucun joueur connecté.' : 'Serveur arrêté.'}</p>
			{:else}
				<ul class="list">
					{#each info.online as name (name)}
						<li>
							<span class="led ok"></span><span class="name">{name}</span>
							{#if canAct}
								<span class="spacer"></span>
								<button class="round sm" aria-label="Nommer {name} opérateur" title="Op" disabled={busy} onclick={() => act('op', name)}>
									<Icon name="shield" size={16} />
								</button>
								<button class="round sm" aria-label="Expulser {name}" title="Expulser" disabled={busy} onclick={() => confirmAct(`Expulser ${name} ?`, 'kick', name)}>
									<Icon name="logout" size={16} />
								</button>
								<button class="round sm" aria-label="Bannir {name}" title="Bannir" disabled={busy} onclick={() => confirmAct(`Bannir ${name} ?`, 'ban', name)}>
									<span class="icon-danger"><Icon name="ban" size={16} /></span>
								</button>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</section>

		{#if can('moderator')}
			<form class="panel" onsubmit={submitAdd}>
				<span class="label">Action sur un joueur</span>
				<div class="form-grid">
					<div>
						<label for="p-target">Pseudo</label>
						<input id="p-target" bind:value={target} required maxlength="17" pattern={'\\.?[A-Za-z0-9_]{1,16}'} autocomplete="off" disabled={!running} />
					</div>
					<div>
						<label for="p-action">Action</label>
						<select id="p-action" bind:value={action} disabled={!running}>
							{#each Object.entries(addActions) as [k, v] (k)}<option value={k}>{v}</option>{/each}
						</select>
					</div>
					{#if action === 'ban' || action === 'kick'}
						<div class="wide">
							<label for="p-reason">Raison (facultatif)</label>
							<input id="p-reason" bind:value={reason} maxlength="200" disabled={!running} />
						</div>
					{/if}
				</div>
				<button class="primary" type="submit" disabled={!running || busy || !target.trim()}>Appliquer</button>
			</form>
		{/if}
	</div>

	<section class="panel">
		<div class="head">
			<span class="label">Whitelist · {info.whitelist.length}</span>
			{#if can('moderator')}
				<span class="spacer"></span>
				<div class="wl-switch">
					<Switch id="wl-on" bind:checked={whitelistOn} disabled={!running || busy} onchange={toggleWhitelist}>Activée</Switch>
				</div>
			{:else}
				<span class="value muted">{info.whitelist_enabled ? 'activée' : 'désactivée'}</span>
			{/if}
		</div>
		{@render players(info.whitelist, 'whitelist.remove', 'Retirer de la whitelist')}
	</section>

	<section class="panel">
		<span class="label">Opérateurs · {info.ops.length}</span>
		{@render players(info.ops, 'deop', 'Retirer les droits opérateur')}
	</section>

	<section class="panel">
		<span class="label">Bannis · {info.banned.length}</span>
		{#if info.banned.length === 0}
			<p class="muted small empty">Aucun joueur banni.</p>
		{:else}
			<div class="table-wrap">
				<table>
					<thead><tr><th>Joueur</th><th>Raison</th><th class="hide-mobile">Le</th><th class="hide-mobile">Par</th><th><span class="sr-only">Actions</span></th></tr></thead>
					<tbody>
						{#each info.banned as b (b.uuid ?? b.name)}
							<tr>
								<td>{b.name}</td>
								<td class="muted">{b.reason ?? ''}</td>
								<td class="value muted hide-mobile">{b.created ?? ''}</td>
								<td class="value muted hide-mobile">{b.source ?? ''}</td>
								<td class="actions">
									{#if canAct}
										<button class="compact" disabled={busy} onclick={() => act('pardon', b.name ?? '')}>Gracier</button>
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>

	<section class="panel">
		<span class="label">Adresses IP bannies · {info.banned_ips.length}</span>
		{#if info.banned_ips.length > 0}
			<div class="table-wrap">
				<table>
					<thead><tr><th>IP</th><th>Raison</th><th class="hide-mobile">Le</th><th><span class="sr-only">Actions</span></th></tr></thead>
					<tbody>
						{#each info.banned_ips as b (b.ip)}
							<tr>
								<td class="value">{b.ip}</td>
								<td class="muted">{b.reason ?? ''}</td>
								<td class="value muted hide-mobile">{b.created ?? ''}</td>
								<td class="actions">
									{#if canAct}
										<button class="compact" disabled={busy} onclick={() => act('pardon-ip', b.ip ?? '')}>Lever</button>
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
		{#if can('moderator')}
			<form class="ip-form" onsubmit={submitIP}>
				<div>
					<label for="ip-addr">Adresse IP</label>
					<input id="ip-addr" class="mono" bind:value={ip} required autocomplete="off" disabled={!running} />
				</div>
				<div>
					<label for="ip-reason">Raison</label>
					<input id="ip-reason" bind:value={ipReason} maxlength="200" disabled={!running} />
				</div>
				<button class="danger" type="submit" disabled={!running || busy || !ip.trim()}>Bannir l'IP</button>
			</form>
		{/if}
	</section>

	<section class="panel">
		<span class="label">Connexions récentes</span>
		{#if info.history.length === 0}
			<p class="muted small empty">Aucune connexion depuis le démarrage de l'agent.</p>
		{:else}
			<ul class="list history">
				{#each info.history.slice(0, 50) as h, i (i)}
					<li>
						<span class="led {h.join ? 'ok' : ''}"></span>
						<span class="name">{h.name}</span>
						<span class="muted small">{h.join ? 'connexion' : 'déconnexion'}</span>
						<span class="spacer"></span>
						<span class="value muted">{fmtDate(h.at)}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{:else if !error}
	<p class="muted">Chargement…</p>
{/if}

{#snippet players(list: { uuid: string; name: string; level?: number }[], removeAction: string, removeLabel: string)}
	{#if list.length === 0}
		<p class="muted small empty">Liste vide.</p>
	{:else}
		<ul class="list">
			{#each list as p (p.uuid)}
				<li>
					<span class="name">{p.name}</span>
					{#if p.level}<span class="value muted">niveau {p.level}</span>{/if}
					<span class="value muted uuid hide-mobile">{p.uuid}</span>
					<span class="spacer"></span>
					{#if canAct}
						<button class="round sm" aria-label="{removeLabel} : {p.name}" title={removeLabel} disabled={busy} onclick={() => act(removeAction, p.name)}>
							<Icon name="x" size={16} />
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

<style>
	.alert {
		margin: 0;
	}
	.cols {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr));
		gap: var(--gap);
	}
	.head {
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 32px;
	}
	.list {
		list-style: none;
		margin: 10px 0 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.list li {
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 34px;
		padding: 0 4px;
	}
	.list .name {
		font-size: 15px;
	}
	.uuid {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-width: 0;
	}
	.history li {
		min-height: 26px;
	}
	.empty {
		margin: 10px 0 0;
	}
	.form-grid {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
		margin: 12px 0 14px;
	}
	.form-grid .wide {
		grid-column: 1 / -1;
	}
	.ip-form {
		display: grid;
		grid-template-columns: minmax(140px, 220px) 1fr auto;
		gap: 12px;
		align-items: end;
		margin-top: 14px;
	}
	.actions {
		text-align: right;
	}
	.wl-switch :global(.switch-row) {
		margin: 0;
	}
	@media (max-width: 640px) {
		.form-grid,
		.ip-form {
			grid-template-columns: 1fr;
		}
	}
</style>
