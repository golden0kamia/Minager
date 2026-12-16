<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { ApiError, del, errorMessage, get, post, put, qs, upload } from '#lib/api.ts';
	import { fmtBytes, fmtDate } from '#lib/format.ts';
	import type { FileEntry, FileList } from '#lib/types.ts';

	let { serverId }: { serverId: string } = $props();

	let cwd = $state('.');
	let entries = $state<FileEntry[]>([]);
	let error = $state('');
	let info = $state('');
	let loading = $state(false);
	let progress = $state<{ name: string; p: number } | null>(null);
	let fileInput = $state<HTMLInputElement>();

	// éditeur
	let editing = $state<{ path: string; original: string } | null>(null);
	let content = $state('');
	let saving = $state(false);
	const dirty = $derived(!!editing && content !== editing.original);

	const join = (dir: string, name: string) => (dir === '.' ? name : `${dir}/${name}`);
	const crumbs = $derived(cwd === '.' ? [] : cwd.split('/'));
	const base = $derived(`/api/servers/${serverId}/files`);

	const langs: Record<string, string> = {
		yml: 'YAML',
		yaml: 'YAML',
		json: 'JSON',
		json5: 'JSON',
		toml: 'TOML',
		properties: 'properties',
		txt: 'texte',
		log: 'journal',
		conf: 'config',
		cfg: 'config',
		ini: 'INI',
		sh: 'shell',
		mcmeta: 'JSON',
		secret: 'secret'
	};
	const ext = (name: string) => name.slice(name.lastIndexOf('.') + 1).toLowerCase();
	const editable = (e: FileEntry) => !e.dir && e.size <= 2 * 1024 * 1024 && (ext(e.name) in langs || !e.name.includes('.'));

	async function load(dir = cwd) {
		loading = true;
		error = '';
		try {
			const l = await get<FileList>(base + qs({ path: dir }));
			cwd = l.path;
			entries = l.entries;
		} catch (e) {
			error = errorMessage(e);
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		void serverId;
		load('.');
	});

	function guard(): boolean {
		return !dirty || confirm('Modifications non enregistrées : les abandonner ?');
	}

	async function open(e: FileEntry) {
		if (e.dir) return load(join(cwd, e.name));
		if (!editable(e) && !confirm(`« ${e.name} » ne semble pas être un fichier texte. L'ouvrir quand même ?`)) return;
		await edit(join(cwd, e.name));
	}

	async function edit(path: string) {
		if (!guard()) return;
		error = info = '';
		try {
			const r = await get<{ content: string }>(`${base}/content` + qs({ path }));
			editing = { path, original: r.content };
			content = r.content;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function save() {
		if (!editing) return;
		saving = true;
		error = info = '';
		try {
			await put(`${base}/content`, { path: editing.path, content });
			editing = { ...editing, original: content };
			info = `${editing.path} enregistré.`;
		} catch (e) {
			error = errorMessage(e);
		} finally {
			saving = false;
		}
	}

	function closeEditor() {
		if (!guard()) return;
		editing = null;
		info = '';
		load();
	}

	function onKey(e: KeyboardEvent) {
		if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
			e.preventDefault();
			save();
		} else if (e.key === 'Tab' && !e.shiftKey) {
			// tabulation dans le texte plutôt que changement de focus
			e.preventDefault();
			const t = e.currentTarget as HTMLTextAreaElement;
			const { selectionStart: s, selectionEnd: en } = t;
			content = content.slice(0, s) + '\t' + content.slice(en);
			requestAnimationFrame(() => t.setSelectionRange(s + 1, s + 1));
		}
	}

	async function run(fn: () => Promise<unknown>, ok?: string) {
		error = info = '';
		try {
			await fn();
			if (ok) info = ok;
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}

	function mkdir() {
		const name = prompt('Nom du nouveau dossier :');
		if (name) run(() => post(`${base}/mkdir`, { path: join(cwd, name) }));
	}

	async function newFile() {
		const name = prompt('Nom du nouveau fichier :');
		if (!name) return;
		const path = join(cwd, name);
		if (entries.some((e) => e.name === name)) return edit(path);
		error = '';
		try {
			await put(`${base}/content`, { path, content: '' });
			await load();
			await edit(path);
		} catch (e) {
			error = errorMessage(e);
		}
	}

	function rename(e: FileEntry) {
		const to = prompt(`Renommer ou déplacer « ${e.name} » (chemin depuis la racine du serveur) :`, join(cwd, e.name));
		if (to && to !== join(cwd, e.name)) run(() => post(`${base}/rename`, { from: join(cwd, e.name), to }));
	}

	function remove(e: FileEntry) {
		const what = e.dir ? `le dossier « ${e.name} » et tout son contenu` : `« ${e.name} »`;
		if (confirm(`Supprimer définitivement ${what} ?`)) run(() => del(base + qs({ path: join(cwd, e.name) })), `${e.name} supprimé.`);
	}

	async function uploadFiles(list: FileList_ | null) {
		if (!list?.length) return;
		error = info = '';
		const files = Array.from(list);
		try {
			for (const f of files) {
				if (entries.some((e) => e.name === f.name) && !confirm(`« ${f.name} » existe déjà : le remplacer ?`)) continue;
				progress = { name: f.name, p: 0 };
				await upload(`${base}/upload` + qs({ path: join(cwd, f.name) }), f, (p) => (progress = { name: f.name, p }));
			}
			info = files.length === 1 ? `${files[0].name} envoyé.` : `${files.length} fichiers envoyés.`;
		} catch (e) {
			error = e instanceof ApiError ? e.message : errorMessage(e);
		} finally {
			progress = null;
			if (fileInput) fileInput.value = '';
			await load();
		}
	}
	type FileList_ = globalThis.FileList;

	let dragOver = $state(false);
	function onDrop(e: DragEvent) {
		e.preventDefault();
		dragOver = false;
		uploadFiles(e.dataTransfer?.files ?? null);
	}
</script>

{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
{#if info}<p class="alert" role="status"><span class="led ok"></span><span>{info}</span></p>{/if}

{#if editing}
	<section class="panel editor">
		<div class="toolbar">
			<button class="round sm" aria-label="Fermer l'éditeur" title="Fermer" onclick={closeEditor}><Icon name="arrowLeft" size={16} /></button>
			<span class="value path" title={editing.path}>{editing.path}</span>
			<span class="label lang">{langs[ext(editing.path)] ?? 'texte'}</span>
			{#if dirty}<span class="led mustard" title="Modifié"></span>{/if}
			<span class="spacer"></span>
			<a class="btn compact" href={`${base}/download` + qs({ path: editing.path })} download><Icon name="download" size={16} />Télécharger</a>
			<button class="primary compact" disabled={!dirty || saving} onclick={save}><Icon name="save" size={16} />{saving ? 'Enregistrement…' : 'Enregistrer'}</button>
		</div>
		<label for="editor" class="sr-only">Contenu de {editing.path}</label>
		<textarea id="editor" class="code" bind:value={content} onkeydown={onKey} spellcheck="false" autocomplete="off" wrap="off"></textarea>
		<p class="muted small">Ctrl+S pour enregistrer. Les fichiers de configuration sont relus au redémarrage du serveur (ou via la commande de rechargement du plugin).</p>
	</section>
{:else}
	<section
		class="panel"
		class:drag={dragOver}
		ondragover={(e) => {
			e.preventDefault();
			dragOver = true;
		}}
		ondragleave={() => (dragOver = false)}
		ondrop={onDrop}
		aria-label="Fichiers du serveur"
	>
		<div class="toolbar">
			<button class="round sm" aria-label="Dossier parent" title="Dossier parent" disabled={cwd === '.'} onclick={() => load(crumbs.slice(0, -1).join('/') || '.')}>
				<Icon name="arrowUp" size={16} />
			</button>
			<nav class="crumbs value" aria-label="Chemin">
				<button class="link" onclick={() => load('.')}>/</button>
				{#each crumbs as c, i (i)}
					<button class="link" onclick={() => load(crumbs.slice(0, i + 1).join('/'))}>{c}</button>{#if i < crumbs.length - 1}<span class="muted">/</span>{/if}
				{/each}
			</nav>
			<span class="spacer"></span>
			<button class="round sm" aria-label="Actualiser" title="Actualiser" onclick={() => load()}><Icon name="refresh" size={16} /></button>
			<button class="round sm" aria-label="Nouveau dossier" title="Nouveau dossier" onclick={mkdir}><Icon name="folderPlus" size={16} /></button>
			<button class="round sm" aria-label="Nouveau fichier" title="Nouveau fichier" onclick={newFile}><Icon name="filePlus" size={16} /></button>
			<button class="compact" onclick={() => fileInput?.click()} disabled={!!progress}><Icon name="upload" size={16} />Envoyer</button>
			<input bind:this={fileInput} type="file" multiple class="sr-only" tabindex="-1" aria-hidden="true" onchange={(e) => uploadFiles(e.currentTarget.files)} />
		</div>

		{#if progress}
			<div class="upload">
				<span class="value">{progress.name}</span>
				<div class="progress" role="progressbar" aria-label="Envoi" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress.p * 100)}>
					<span style="width: {progress.p * 100}%"></span>
				</div>
			</div>
		{/if}

		<div class="table-wrap">
			<table>
				<thead>
					<tr><th>Nom</th><th class="num">Taille</th><th class="hide-mobile">Modifié</th><th><span class="sr-only">Actions</span></th></tr>
				</thead>
				<tbody>
					{#each entries as e (e.name)}
						<tr>
							<td>
								<button class="link entry" onclick={() => open(e)} title={e.dir ? 'Ouvrir le dossier' : 'Ouvrir dans l’éditeur'}>
									<span class={e.dir ? 'dir' : 'muted'}><Icon name={e.dir ? 'folder' : 'file'} size={16} /></span>{e.name}
								</button>
							</td>
							<td class="num value muted">{e.dir ? '' : fmtBytes(e.size)}</td>
							<td class="value muted hide-mobile">{fmtDate(e.mod_time)}</td>
							<td class="actions">
								{#if !e.dir}
									<a class="btn round sm" href={`${base}/download` + qs({ path: join(cwd, e.name) })} download aria-label="Télécharger {e.name}" title="Télécharger">
										<Icon name="download" size={16} />
									</a>
								{/if}
								<button class="round sm" aria-label="Renommer {e.name}" title="Renommer / déplacer" onclick={() => rename(e)}><Icon name="pencil" size={16} /></button>
								<button class="round sm" aria-label="Supprimer {e.name}" title="Supprimer" onclick={() => remove(e)}>
									<span class="icon-danger"><Icon name="trash" size={16} /></span>
								</button>
							</td>
						</tr>
					{:else}
						<tr><td colspan="4" class="muted small">{loading ? 'Chargement…' : 'Dossier vide.'}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
		<p class="muted small drop">Glisser-déposer des fichiers ici pour les envoyer dans ce dossier.</p>
	</section>
{/if}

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
	.crumbs {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 2px;
		min-width: 0;
	}
	button.link {
		min-height: 28px;
		padding: 0 4px;
		background: none;
		box-shadow: none;
		text-transform: none;
		letter-spacing: normal;
		font: inherit;
		color: var(--text);
	}
	button.link:hover {
		color: var(--teal-text);
	}
	.entry {
		gap: 10px;
		font-size: 14px !important;
		justify-content: flex-start;
	}
	.dir {
		color: var(--mustard);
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
	.upload {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 12px;
		align-items: center;
		margin-bottom: 10px;
	}
	.drag {
		outline: 2px dashed var(--accent);
		outline-offset: -6px;
	}
	.drop {
		margin: 10px 0 0;
	}
	.editor {
		display: flex;
		flex-direction: column;
	}
	.editor p {
		margin: 8px 0 0;
	}
	.path {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-width: 0;
	}
	.lang {
		font-size: 10px;
	}
	.code {
		min-height: 60vh;
		font-family: var(--mono);
		font-size: 13px;
		line-height: 1.5;
		tab-size: 4;
		white-space: pre;
		overflow: auto;
		resize: vertical;
	}
</style>
