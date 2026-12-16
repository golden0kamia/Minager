<script lang="ts">
	import { untrack } from 'svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Slider from '#lib/components/Slider.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { get, patch, put, errorMessage } from '#lib/api.ts';
	import { aikarFlags, velocityFlags } from '#lib/format.ts';
	import { backupIntervals, knownKeys, propGroups } from '#lib/properties.ts';
	import type { Properties, Server, Status } from '#lib/types.ts';

	let { server, status, onsaved }: { server: Server; status: Status; onsaved: (s: Server) => void } = $props();

	// ---------- Exécution (spec du serveur) ----------
	const proxy = $derived(server.type === 'velocity');
	const memOptions = [512, 1024, 1536, 2048, 3072, 4096, 5120, 6144, 8192, 10240, 12288, 16384, 24576, 32768];
	const nearestMem = (mb: number) =>
		memOptions.reduce((best, v, i) => (Math.abs(v - mb) < Math.abs(memOptions[best] - mb) ? i : best), 0);

	// copie locale éditable, initialisée une fois depuis le serveur reçu
	const init = untrack(() => $state.snapshot(server));
	let memIdx = $state(nearestMem(init.memory_mb));
	const memory = $derived(memOptions[memIdx]);
	let javaImage = $state(init.java_image);
	let flagsText = $state(init.jvm_flags.join('\n'));
	let autoRestart = $state(init.auto_restart);
	let autoRestartMax = $state(init.auto_restart_max || 3);
	let backupHours = $state(init.backup_interval_hours);
	let backupKeep = $state(init.backup_keep);
	let specError = $state('');
	let specInfo = $state('');
	let savingSpec = $state(false);

	const flags = $derived(
		flagsText
			.split(/\s+/)
			.map((f) => f.trim())
			.filter(Boolean)
	);

	async function saveSpec(e: SubmitEvent) {
		e.preventDefault();
		savingSpec = true;
		specError = specInfo = '';
		try {
			const s = await patch<Server>(`/api/servers/${server.id}`, {
				memory_mb: memory,
				java_image: javaImage.trim(),
				jvm_flags: flags,
				auto_restart: autoRestart,
				auto_restart_max: Number(autoRestartMax),
				backup_keep: Number(backupKeep),
				backup_interval_hours: Number(backupHours)
			});
			onsaved(s);
			specInfo =
				status === 'stopped' || status === 'crashed' || status === 'error'
					? 'Enregistré.'
					: 'Enregistré. Mémoire, image et options JVM s’appliqueront au prochain démarrage.';
		} catch (err) {
			specError = errorMessage(err);
		} finally {
			savingSpec = false;
		}
	}

	// ---------- server.properties ----------
	let pfile = $state<Properties | null>(null);
	let vals = $state<Record<string, string>>({});
	let propsError = $state('');
	let propsInfo = $state('');
	let savingProps = $state(false);

	async function loadProps() {
		try {
			pfile = await get<Properties>(`/api/servers/${server.id}/properties`);
			vals = { ...pfile.values };
			propsError = '';
		} catch (e) {
			propsError = errorMessage(e);
		}
	}
	$effect(() => {
		void server.id;
		if (!proxy) loadProps(); // pas de server.properties sur Velocity
	});

	const changed = $derived(pfile ? Object.keys(vals).filter((k) => vals[k] !== pfile!.values[k]) : []);
	const others = $derived(pfile ? pfile.keys.filter((k) => !knownKeys.has(k)) : []);

	async function saveProps(e: SubmitEvent) {
		e.preventDefault();
		if (!changed.length) return;
		savingProps = true;
		propsError = propsInfo = '';
		try {
			const values: Record<string, string> = {};
			for (const k of changed) values[k] = vals[k];
			await put(`/api/servers/${server.id}/properties`, { values });
			propsInfo = `${changed.length} propriété(s) enregistrée(s) — prises en compte au prochain redémarrage.`;
			await loadProps();
		} catch (err) {
			propsError = errorMessage(err);
		} finally {
			savingProps = false;
		}
	}
</script>

<form class="panel form" onsubmit={saveSpec}>
	<span class="label">Exécution</span>
	{#if specError}<p class="alert" role="alert"><span class="led rec"></span><span>{specError}</span></p>{/if}
	{#if specInfo}<p class="alert" role="status"><span class="led ok"></span><span>{specInfo}</span></p>{/if}

	<div class="field">
		<label for="s-mem">Mémoire (heap Java, -Xms = -Xmx)</label>
		<Slider id="s-mem" bind:value={memIdx} min={0} max={memOptions.length - 1} display="{memory / 1024} Go" />
	</div>
	<div class="field">
		<label for="s-image">Image Java</label>
		<input id="s-image" class="mono" bind:value={javaImage} placeholder="automatique selon la version (eclipse-temurin)" />
	</div>
	<div class="field">
		<div class="row between">
			<label for="s-flags">Options JVM (une par ligne)</label>
			<span class="row">
				{#if proxy}
					<button type="button" class="compact" onclick={() => (flagsText = velocityFlags.join('\n'))}>Flags Velocity</button>
				{:else}
					<button type="button" class="compact" onclick={() => (flagsText = aikarFlags.join('\n'))}>Flags Aikar</button>
				{/if}
				<button type="button" class="compact" onclick={() => (flagsText = '')}>Vider</button>
			</span>
		</div>
		<textarea id="s-flags" class="mono flags" rows="6" bind:value={flagsText} spellcheck="false"></textarea>
		<p class="muted small hint">-Xms/-Xmx sont fixés par la mémoire ci-dessus ; -jar est refusé.</p>
	</div>

	<span class="label">Redémarrage automatique</span>
	<div class="well sub">
		<Switch id="s-auto" bind:checked={autoRestart}>Redémarrer après un crash</Switch>
		<div class="inline">
			<label for="s-retries">Tentatives max</label>
			<input id="s-retries" class="mono num" type="number" min="1" max="20" bind:value={autoRestartMax} disabled={!autoRestart} />
		</div>
		<p class="muted small">Attente croissante entre les tentatives (10 s, 20 s, 40 s… 5 min max) ; compteur remis à zéro après 10 min de fonctionnement.</p>
	</div>

	<span class="label">Sauvegardes planifiées</span>
	<div class="well sub cols2">
		<div>
			<label for="s-bk-int">Fréquence</label>
			<select id="s-bk-int" bind:value={backupHours}>
				{#each Object.entries(backupIntervals) as [h, l] (h)}<option value={Number(h)}>{l}</option>{/each}
				{#if !(backupHours in backupIntervals)}<option value={backupHours}>Toutes les {backupHours} h</option>{/if}
			</select>
		</div>
		<div>
			<label for="s-bk-keep">Sauvegardes automatiques conservées</label>
			<input id="s-bk-keep" class="mono" type="number" min="0" max="1000" bind:value={backupKeep} />
		</div>
		<p class="muted small span">Uniquement quand le serveur tourne. 0 = tout conserver ; les sauvegardes manuelles ne sont jamais supprimées automatiquement.</p>
	</div>

	<div class="row">
		<button class="primary" type="submit" disabled={savingSpec}><Icon name="save" size={16} />{savingSpec ? 'Enregistrement…' : 'Enregistrer'}</button>
	</div>
</form>

{#if !proxy}
<form class="panel form" onsubmit={saveProps}>
	<div class="row between">
		<span class="label">server.properties</span>
		<button type="button" class="round sm" aria-label="Recharger" title="Recharger" onclick={loadProps}><Icon name="refresh" size={16} /></button>
	</div>
	{#if propsError}<p class="alert" role="alert"><span class="led rec"></span><span>{propsError}</span></p>{/if}
	{#if propsInfo}<p class="alert" role="status"><span class="led ok"></span><span>{propsInfo}</span></p>{/if}

	{#if pfile}
		{#if pfile.keys.length < 10}
			<p class="muted small">Le fichier sera complété par le serveur à son premier démarrage ; les autres propriétés apparaîtront alors ici.</p>
		{/if}
		{#each propGroups as g (g.title)}
			{@const present = g.props.filter((p) => p.key in vals)}
			{#if present.length}
				<fieldset>
					<legend>{g.title}</legend>
					<div class="props">
						{#each present as p (p.key)}
							<div class="prop" class:bool={p.kind === 'bool'}>
								{#if p.kind === 'bool'}
									<Switch id="pr-{p.key}" checked={vals[p.key] === 'true'} disabled={p.readonly} onchange={(v) => (vals[p.key] = String(v))}>
										{p.label}
									</Switch>
								{:else}
									<label for="pr-{p.key}">{p.label}</label>
									{#if p.kind === 'select'}
										<select id="pr-{p.key}" bind:value={vals[p.key]} disabled={p.readonly}>
											{#each Object.entries(p.options ?? {}) as [k, l] (k)}<option value={k}>{l}</option>{/each}
											{#if !(vals[p.key] in (p.options ?? {}))}<option value={vals[p.key]}>{vals[p.key] || '(vide)'}</option>{/if}
										</select>
									{:else if p.kind === 'number'}
										<input id="pr-{p.key}" class="mono" type="number" min={p.min} max={p.max} bind:value={() => vals[p.key], (v) => (vals[p.key] = v == null ? '' : String(v))} readonly={p.readonly} />
									{:else}
										<input id="pr-{p.key}" bind:value={vals[p.key]} readonly={p.readonly} />
									{/if}
								{/if}
								<code class="key">{p.key}</code>
								{#if p.warn}<p class="small warn"><span class="led mustard"></span>{p.warn}</p>{/if}
								{#if p.help}<p class="muted small">{p.help}</p>{/if}
							</div>
						{/each}
					</div>
				</fieldset>
			{/if}
		{/each}
		{#if others.length}
			<details>
				<summary>Autres propriétés ({others.length})</summary>
				<div class="props others">
					{#each others as k (k)}
						<div class="prop">
							<label for="pr-{k}" class="mono">{k}</label>
							<input id="pr-{k}" class="mono" bind:value={vals[k]} />
						</div>
					{/each}
				</div>
			</details>
		{/if}
		<div class="row save">
			<button class="primary" type="submit" disabled={savingProps || !changed.length}>
				<Icon name="save" size={16} />{savingProps ? 'Enregistrement…' : changed.length ? `Enregistrer (${changed.length})` : 'Aucune modification'}
			</button>
			{#if changed.length}<button type="button" onclick={() => pfile && (vals = { ...pfile.values })}>Annuler</button>{/if}
		</div>
	{:else if !propsError}
		<p class="muted">Chargement…</p>
	{/if}
</form>
{/if}

<style>
	.form {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.form > .label {
		margin-top: 4px;
	}
	.alert,
	.field {
		margin: 0;
	}
	.between {
		justify-content: space-between;
	}
	.flags {
		font-family: var(--mono);
		font-size: 12px;
		resize: vertical;
	}
	.hint {
		margin: 6px 0 0;
	}
	.sub {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.sub p {
		margin: 0;
	}
	.inline {
		display: flex;
		align-items: center;
		gap: 12px;
	}
	.inline label {
		margin: 0;
	}
	.num {
		width: 90px;
	}
	.cols2 {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
	}
	.cols2 .span {
		grid-column: 1 / -1;
	}
	.props {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr));
		gap: 14px 20px;
	}
	.prop {
		display: flex;
		flex-direction: column;
		gap: 4px;
		min-width: 0;
	}
	.prop :global(.switch-row) {
		margin: 0;
	}
	.prop p {
		margin: 0;
	}
	.prop.bool {
		justify-content: flex-start;
	}
	.key {
		font-size: 11px;
		color: var(--text-muted);
	}
	.warn {
		display: flex;
		gap: 8px;
		align-items: baseline;
	}
	.others {
		margin-top: 10px;
	}
	.save {
		margin-top: 4px;
	}
	@media (max-width: 640px) {
		.cols2 {
			grid-template-columns: 1fr;
		}
	}
</style>
