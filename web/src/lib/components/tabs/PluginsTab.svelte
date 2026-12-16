<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { ApiError, del, errorMessage, get, post, qs, upload } from '#lib/api.ts';
	import { fmtBytes, fmtDate } from '#lib/format.ts';
	import type { FileEntry, FileList, Server } from '#lib/types.ts';

	let { server }: { server: Server } = $props();

	// Fabric : mods/ ; Paper / Purpur : plugins/
	const dir = $derived(server.type === 'fabric' ? 'mods' : 'plugins');
	const noun = $derived(server.type === 'fabric' ? 'mod' : 'plugin');
	const base = $derived(`/api/servers/${server.id}/files`);

	let items = $state<(FileEntry & { enabled: boolean; label: string })[]>([]);
	let missing = $state(false);
	let error = $state('');
	let info = $state('');
	let loading = $state(true);
	let progress = $state<{ name: string; p: number } | null>(null);
	let fileInput = $state<HTMLInputElement>();

	const DISABLED = '.disabled';

	async function load() {
		loading = true;
		try {
			const l = await get<FileList>(base + qs({ path: dir }));
			missing = false;
			items = l.entries
				.filter((e) => !e.dir && (e.name.endsWith('.jar') || e.name.endsWith('.jar' + DISABLED)))
				.map((e) => {
					const enabled = e.name.endsWith('.jar');
					return { ...e, enabled, label: enabled ? e.name : e.name.slice(0, -DISABLED.length) };
				})
				.sort((a, b) => a.label.localeCompare(b.label));
			error = '';
		} catch (e) {
			if (e instanceof ApiError && e.status === 404) {
				missing = true;
				items = [];
			} else error = errorMessage(e);
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		void server.id;
		load();
	});

	async function toggle(it: (typeof items)[number], on: boolean) {
		error = info = '';
		const from = `${dir}/${it.name}`;
		const to = on ? `${dir}/${it.label}` : `${dir}/${it.label}${DISABLED}`;
		try {
			await post(`${base}/rename`, { from, to });
			info = `${it.label} ${on ? 'activé' : 'désactivé'} — effectif au prochain redémarrage.`;
		} catch (e) {
			error = errorMessage(e);
		}
		await load();
	}

	async function remove(it: (typeof items)[number]) {
		if (!confirm(`Supprimer ${it.label} ? Ses fichiers de configuration (dossier du ${noun}) sont conservés.`)) return;
		error = info = '';
		try {
			await del(base + qs({ path: `${dir}/${it.name}` }));
			info = `${it.label} supprimé — effectif au prochain redémarrage.`;
		} catch (e) {
			error = errorMessage(e);
		}
		await load();
	}

	async function uploadJars(list: globalThis.FileList | null) {
		if (!list?.length) return;
		error = info = '';
		const files = Array.from(list).filter((f) => f.name.endsWith('.jar'));
		if (!files.length) {
			error = 'Seuls les fichiers .jar sont acceptés.';
			return;
		}
		try {
			if (missing) await post(`${base}/mkdir`, { path: dir });
			for (const f of files) {
				if (items.some((i) => i.label === f.name) && !confirm(`${f.name} existe déjà : le remplacer ?`)) continue;
				progress = { name: f.name, p: 0 };
				await upload(`${base}/upload` + qs({ path: `${dir}/${f.name}` }), f, (p) => (progress = { name: f.name, p }));
			}
			info = `${files.length} fichier(s) envoyé(s) — redémarrer le serveur pour les charger.`;
		} catch (e) {
			error = errorMessage(e);
		} finally {
			progress = null;
			if (fileInput) fileInput.value = '';
			await load();
		}
	}
</script>

{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
{#if info}<p class="alert" role="status"><span class="led ok"></span><span>{info}</span></p>{/if}

<section class="panel">
	<div class="toolbar">
		<span class="label">{noun === 'mod' ? 'Mods' : 'Plugins'} · <code>{dir}/</code> · {items.filter((i) => i.enabled).length}/{items.length} actifs</span>
		<span class="spacer"></span>
		<button class="round sm" aria-label="Actualiser" title="Actualiser" onclick={load}><Icon name="refresh" size={16} /></button>
		<button class="primary compact" onclick={() => fileInput?.click()} disabled={!!progress}><Icon name="upload" size={16} />Ajouter des .jar</button>
		<input bind:this={fileInput} type="file" accept=".jar" multiple class="sr-only" tabindex="-1" aria-hidden="true" onchange={(e) => uploadJars(e.currentTarget.files)} />
	</div>

	{#if progress}
		<div class="upload">
			<span class="value">{progress.name}</span>
			<div class="progress" role="progressbar" aria-label="Envoi" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress.p * 100)}>
				<span style="width: {progress.p * 100}%"></span>
			</div>
		</div>
	{/if}

	{#if loading && !items.length}
		<p class="muted">Chargement…</p>
	{:else if !items.length}
		<p class="muted small">Aucun {noun} installé{missing ? ` (le dossier ${dir}/ sera créé au premier envoi)` : ''}.</p>
	{:else}
		<div class="table-wrap">
			<table>
				<thead><tr><th>Actif</th><th>Fichier</th><th class="num hide-mobile">Taille</th><th class="hide-mobile">Modifié</th><th><span class="sr-only">Actions</span></th></tr></thead>
				<tbody>
					{#each items as it (it.name)}
						<tr class:off={!it.enabled}>
							<td class="sw">
								<Switch id="pl-{it.label}" checked={it.enabled} onchange={(v) => toggle(it, v)}>
									<span class="sr-only">{it.label} actif</span>
								</Switch>
							</td>
							<td class="name">{it.label}</td>
							<td class="num value muted hide-mobile">{fmtBytes(it.size)}</td>
							<td class="value muted hide-mobile">{fmtDate(it.mod_time)}</td>
							<td class="actions">
								<a class="btn round sm" href={`${base}/download` + qs({ path: `${dir}/${it.name}` })} download aria-label="Télécharger {it.label}" title="Télécharger">
									<Icon name="download" size={16} />
								</a>
								<button class="round sm" aria-label="Supprimer {it.label}" title="Supprimer" onclick={() => remove(it)}>
									<span class="icon-danger"><Icon name="trash" size={16} /></span>
								</button>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
	<p class="muted small note">
		Désactiver renomme le fichier en <code>.jar.disabled</code>. Les changements sont pris en compte au prochain redémarrage.
		{#if server.type !== 'fabric'}Les configurations sont dans <code>plugins/&lt;nom&gt;/</code> (onglet Fichiers).{:else}Les configurations sont dans <code>config/</code> (onglet Fichiers).{/if}
	</p>
</section>

<style>
	.alert {
		margin: 0;
	}
	.toolbar {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.upload {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 12px;
		align-items: center;
		margin-bottom: 10px;
	}
	.sw :global(.switch-row) {
		margin: 0;
	}
	.name {
		font-size: 14px;
	}
	tr.off .name {
		color: var(--text-muted);
		text-decoration: line-through;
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
