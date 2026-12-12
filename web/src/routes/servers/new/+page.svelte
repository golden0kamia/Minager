<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { get, post, errorMessage } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { aikarFlags, typeLabels } from '#lib/format.ts';
	import type { Agent, Server } from '#lib/types.ts';

	let agents = $state<Agent[]>([]);
	let servers = $state<Server[]>([]);
	let versions = $state<string[]>([]);
	let versionsError = $state('');
	let loadingVersions = $state(false);

	let agentId = $state('');
	let name = $state('');
	let type = $state<'paper' | 'purpur' | 'fabric'>('paper');
	let version = $state('');
	let memory = $state(4096);
	let port = $state(25565);
	let aikar = $state(true);
	let eula = $state(false);
	let error = $state('');
	let submitting = $state(false);
	let portTouched = false;

	const onlineAgents = $derived(agents.filter((a) => live.agents[a.id]?.online ?? a.live.online));
	const memOptions = [1024, 2048, 3072, 4096, 6144, 8192, 10240, 12288, 16384, 24576, 32768];

	onMount(async () => {
		try {
			[agents, servers] = await Promise.all([get<Agent[]>('/api/agents'), get<Server[]>('/api/servers')]);
			if (!agentId && onlineAgents.length) agentId = onlineAgents[0].id;
		} catch (e) {
			error = errorMessage(e);
		}
	});

	// Port suggéré : premier port libre à partir de 25565 sur la machine choisie.
	$effect(() => {
		const used = new Set(servers.filter((s) => s.agent_id === agentId).map((s) => s.port));
		if (portTouched) return;
		let p = 25565;
		while (used.has(p)) p++;
		port = p;
	});

	$effect(() => {
		const t = type;
		loadingVersions = true;
		versionsError = '';
		get<string[]>(`/api/versions/${t}`)
			.then((v) => {
				if (t !== type) return;
				versions = v;
				version = v[0] ?? '';
			})
			.catch((e) => (versionsError = errorMessage(e)))
			.finally(() => (loadingVersions = false));
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		submitting = true;
		error = '';
		try {
			const s = await post<Server>('/api/servers', {
				agent_id: agentId,
				name,
				type,
				mc_version: version,
				memory_mb: memory,
				port,
				jvm_flags: aikar ? aikarFlags : [],
				accept_eula: eula
			});
			await goto(`/servers/${s.id}?tab=console`);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			submitting = false;
		}
	}
</script>

<h1>Nouveau serveur</h1>

{#if !can('admin')}
	<div class="error">Réservé aux administrateurs.</div>
{:else}
	<form class="card form" onsubmit={submit}>
		{#if error}<div class="error">{error}</div>{/if}

		<div class="field">
			<label for="name">Nom</label>
			<input id="name" bind:value={name} maxlength="48" required placeholder="ex. Survie" />
		</div>

		<div class="field">
			<label for="agent">Machine</label>
			{#if agents.length === 0}
				<p class="muted small">Aucune machine. <a href="/admin/agents">Enrôler une machine</a></p>
			{:else}
				<select id="agent" bind:value={agentId} required>
					{#each agents as a (a.id)}
						{@const online = live.agents[a.id]?.online ?? a.live.online}
						<option value={a.id} disabled={!online}>{a.name}{online ? '' : ' (hors ligne)'}</option>
					{/each}
				</select>
			{/if}
		</div>

		<fieldset class="field">
			<legend>Type</legend>
			<div class="row types">
				{#each Object.entries(typeLabels) as [k, v] (k)}
					<label class="type" class:sel={type === k}>
						<input type="radio" name="type" value={k} bind:group={type} />
						{v}
					</label>
				{/each}
			</div>
		</fieldset>

		<div class="cols">
			<div class="field">
				<label for="version">Version Minecraft</label>
				{#if versionsError}
					<input id="version" bind:value={version} required placeholder="ex. 1.21.4" />
					<p class="muted small">Liste indisponible ({versionsError}) — saisir la version.</p>
				{:else}
					<select id="version" bind:value={version} required disabled={loadingVersions}>
						{#each versions as v (v)}<option value={v}>{v}</option>{/each}
					</select>
				{/if}
			</div>
			<div class="field">
				<label for="mem">Mémoire (heap Java)</label>
				<select id="mem" bind:value={memory}>
					{#each memOptions as m (m)}<option value={m}>{m / 1024} Go</option>{/each}
				</select>
			</div>
			<div class="field">
				<label for="port">Port interne</label>
				<input id="port" type="number" min="1024" max="65535" bind:value={port} oninput={() => (portTouched = true)} required />
			</div>
		</div>

		<div class="field">
			<label class="check"><input type="checkbox" bind:checked={aikar} /> Flags JVM d'Aikar (recommandé)</label>
			<label class="check">
				<input type="checkbox" bind:checked={eula} required />
				J'accepte l'<a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer">EULA Minecraft</a>
			</label>
		</div>

		<p class="muted small">
			Le serveur est créé avec <code>online-mode=false</code> : il doit rester joignable uniquement depuis le réseau
			privé, derrière Velocity.
		</p>

		<div class="row">
			<button class="primary" type="submit" disabled={submitting || !agentId || !version || !eula}>
				{submitting ? 'Création…' : 'Créer le serveur'}
			</button>
			<a href="/">Annuler</a>
		</div>
	</form>
{/if}

<style>
	.form {
		max-width: 720px;
	}
	fieldset {
		border: 0;
		padding: 0;
		margin: 0 0 1rem;
	}
	legend {
		font-size: 0.85rem;
		color: var(--muted);
		margin-bottom: 0.25rem;
	}
	.type {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		margin: 0;
		padding: 0.45rem 0.9rem;
		border: 1px solid var(--border);
		border-radius: 8px;
		color: var(--text);
		cursor: pointer;
		font-size: 0.95rem;
	}
	.type.sel {
		border-color: var(--accent);
	}
	.cols {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0 1rem;
	}
	.check {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		color: var(--text);
		font-size: 0.95rem;
		margin-bottom: 0.5rem;
	}
	@media (max-width: 640px) {
		.cols {
			grid-template-columns: 1fr;
		}
	}
</style>
