<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { del, errorMessage, get, post } from '#lib/api.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { live } from '#lib/live.svelte.ts';
	import { fmtBytes, fmtDate } from '#lib/format.ts';
	import { backupIntervals } from '#lib/properties.ts';
	import type { BackupList, Server, Status } from '#lib/types.ts';

	let { server, status, onsettings }: { server: Server; status: Status; onsettings: () => void } = $props();

	let list = $state<BackupList | null>(null);
	let error = $state('');
	let info = $state('');
	let starting = $state(false);

	const base = $derived(`/api/servers/${server.id}/backups`);
	const ev = $derived(live.backups[server.id]);
	// opération en cours : événement temps réel, sinon état renvoyé par la liste
	const running = $derived(ev ? (ev.running ? ev.op : '') : (list?.running ?? ''));
	const stopped = $derived(status === 'stopped' || status === 'crashed' || status === 'error');

	async function load() {
		try {
			list = await get<BackupList>(base);
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void server.id;
		load();
	});

	// fin d'une opération (ou début lancé ailleurs) : recharger la liste
	const mountedAt = Date.now();
	$effect(() => {
		const e = ev;
		if (!e) return;
		if (!e.running && e.t > mountedAt) {
			if (e.error) error = `${e.op === 'restore' ? 'Restauration' : 'Sauvegarde'} échouée : ${e.error}`;
			else info = e.op === 'restore' ? `Restauration de ${e.name} terminée.` : `Sauvegarde ${e.name} terminée.`;
		}
		load();
	});

	async function create() {
		starting = true;
		error = info = '';
		try {
			await post(base);
			info =
				status === 'running' && server.type !== 'velocity'
					? 'Sauvegarde lancée (save-off / save-all, puis archivage)…'
					: 'Sauvegarde lancée…';
		} catch (e) {
			error = errorMessage(e);
		} finally {
			starting = false;
		}
	}

	async function restore(name: string) {
		const typed = prompt(
			`Restaurer ${name} ?\n\nLes données actuelles du serveur seront remplacées (elles sont conservées dans le dossier .deleted de la machine).\n\nTapez RESTAURER pour confirmer :`
		);
		if (typed !== 'RESTAURER') return;
		error = info = '';
		try {
			await post(`${base}/${encodeURIComponent(name)}/restore`);
			info = 'Restauration lancée…';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function remove(name: string) {
		if (!confirm(`Supprimer définitivement la sauvegarde ${name} ?`)) return;
		error = info = '';
		try {
			await del(`${base}/${encodeURIComponent(name)}`);
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}

	const total = $derived(list?.backups.reduce((n, b) => n + b.size, 0) ?? 0);
</script>

{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
{#if info && !error}<p class="alert" role="status"><span class="led ok"></span><span>{info}</span></p>{/if}

<section class="panel">
	<div class="toolbar">
		<div class="summary">
			<span class="label">Sauvegardes · {list?.backups.length ?? '—'} · {fmtBytes(total)}</span>
			<span class="muted small">
				Planification : {backupIntervals[server.backup_interval_hours] ?? `toutes les ${server.backup_interval_hours} h`}
				{#if server.backup_interval_hours > 0}· {server.backup_keep ? `${server.backup_keep} conservées` : 'toutes conservées'}{/if}
				{#if can('admin')}· <button class="link" onclick={onsettings}>modifier</button>{/if}
			</span>
		</div>
		<span class="spacer"></span>
		{#if running}
			<span class="busy"><span class="led accent blink"></span><span class="value">{running === 'restore' ? 'Restauration' : 'Sauvegarde'} en cours…</span></span>
		{/if}
		<button class="round sm" aria-label="Actualiser" title="Actualiser" onclick={load}><Icon name="refresh" size={16} /></button>
		{#if can('moderator')}
			<button class="primary compact" disabled={!!running || starting || status === 'installing'} onclick={create}>
				<Icon name="archive" size={16} />Sauvegarder maintenant
			</button>
		{/if}
	</div>

	{#if !list}
		{#if !error}<p class="muted">Chargement…</p>{/if}
	{:else if list.backups.length === 0}
		<p class="muted small">Aucune sauvegarde.</p>
	{:else}
		<div class="table-wrap">
			<table>
				<thead><tr><th>Date</th><th>Type</th><th class="num">Taille</th><th class="hide-mobile">Archive</th><th><span class="sr-only">Actions</span></th></tr></thead>
				<tbody>
					{#each list.backups as b (b.name)}
						<tr>
							<td>{fmtDate(b.created_at)}</td>
							<td><span class="tag">{b.auto ? 'auto' : 'manuelle'}</span></td>
							<td class="num value muted">{fmtBytes(b.size)}</td>
							<td class="value muted hide-mobile">{b.name}</td>
							<td class="actions">
								{#if can('admin')}
									<a class="btn round sm" href={`${base}/${encodeURIComponent(b.name)}/download`} download aria-label="Télécharger {b.name}" title="Télécharger">
										<Icon name="download" size={16} />
									</a>
									<button
										class="compact"
										disabled={!stopped || !!running}
										title={stopped ? 'Restaurer cette sauvegarde' : 'Arrêter le serveur pour restaurer'}
										onclick={() => restore(b.name)}
									>
										<Icon name="history" size={16} />Restaurer
									</button>
									<button class="round sm" aria-label="Supprimer {b.name}" title="Supprimer" disabled={!!running} onclick={() => remove(b.name)}>
										<span class="icon-danger"><Icon name="trash" size={16} /></span>
									</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
	<p class="muted small note">
		Archives <code>tar.zst</code> stockées sur la machine {server.agent_name} (hors <code>logs/</code>, <code>cache/</code>, <code>libraries/</code> et <code>versions/</code>, régénérés au démarrage). Serveur
		démarré : sauvegarde à chaud avec <code>save-off</code> / <code>save-all</code>. La restauration exige un serveur arrêté.
	</p>
</section>

<style>
	.alert {
		margin: 0;
	}
	.toolbar {
		display: flex;
		align-items: center;
		gap: 10px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.summary {
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.busy {
		display: inline-flex;
		align-items: center;
		gap: 8px;
	}
	button.link {
		min-height: 0;
		padding: 0;
		background: none;
		box-shadow: none;
		text-transform: none;
		letter-spacing: normal;
		font: inherit;
		color: var(--teal-text);
		text-decoration: underline;
	}
	.tag {
		font-family: var(--mono);
		font-size: 11px;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--text-muted);
	}
	.num {
		text-align: right;
	}
	.actions {
		text-align: right;
		white-space: nowrap;
	}
	.actions > :global(*) {
		display: inline-flex;
		vertical-align: middle;
	}
	.actions > :global(* + *) {
		margin-left: 6px;
	}
	.note {
		margin: 12px 0 0;
	}
</style>
