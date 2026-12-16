<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import Switch from '#lib/components/Switch.svelte';
	import Slider from '#lib/components/Slider.svelte';
	import { get, post, errorMessage } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { aikarFlags, serverTypeLabels } from '#lib/format.ts';
	import type { Agent, Server } from '#lib/types.ts';

	let agents = $state<Agent[]>([]);
	let servers = $state<Server[]>([]);
	let versions = $state<string[]>([]);
	let versionsError = $state('');
	let loadingVersions = $state(false);

	const memOptions = [1024, 2048, 3072, 4096, 6144, 8192, 10240, 12288, 16384, 24576, 32768];

	let agentId = $state('');
	let name = $state('');
	let type = $state<'paper' | 'purpur' | 'fabric'>('paper');
	let version = $state('');
	let memIdx = $state(memOptions.indexOf(4096));
	const memory = $derived(memOptions[memIdx]);
	let port = $state(25565);
	let aikar = $state(true);
	let eula = $state(false);
	let error = $state('');
	let submitting = $state(false);
	let portTouched = false;

	const onlineAgents = $derived(agents.filter((a) => live.agents[a.id]?.online ?? a.live.online));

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

<div class="page-head">
	<div>
		<span class="label">Administration</span>
		<h1>Nouveau serveur</h1>
	</div>
</div>

{#if !can('admin')}
	<p class="alert"><span class="led rec"></span><span>Réservé aux administrateurs.</span></p>
{:else}
	<form class="panel form" onsubmit={submit}>
		{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}

		<div class="cols two">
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
		</div>

		<fieldset>
			<legend>Type</legend>
			<div class="choice">
				{#each Object.entries(serverTypeLabels) as [k, v] (k)}
					<label>
						<input type="radio" name="type" value={k} bind:group={type} />
						<span class="led"></span>{v}
					</label>
				{/each}
			</div>
		</fieldset>

		<div class="cols two">
			<div class="field">
				<label for="version">Version Minecraft</label>
				{#if versionsError}
					<input id="version" bind:value={version} required placeholder="ex. 1.21.4" />
					<p class="muted small hint">Liste indisponible ({versionsError}) — saisir la version.</p>
				{:else}
					<select id="version" bind:value={version} required disabled={loadingVersions}>
						{#each versions as v (v)}<option value={v}>{v}</option>{/each}
					</select>
				{/if}
			</div>
			<div class="field">
				<label for="port">Port interne</label>
				<input
					id="port"
					class="mono"
					type="number"
					min="1024"
					max="65535"
					bind:value={port}
					oninput={() => (portTouched = true)}
					required
				/>
			</div>
		</div>

		<div class="field">
			<label for="mem">Mémoire (heap Java)</label>
			<Slider id="mem" bind:value={memIdx} min={0} max={memOptions.length - 1} display="{memory / 1024} Go" />
		</div>

		<div class="well options">
			<Switch id="aikar" bind:checked={aikar}>Flags JVM d'Aikar (recommandé)</Switch>
			<Switch id="eula" bind:checked={eula}>
				J'accepte l'<a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer">EULA Minecraft</a>
			</Switch>
		</div>

		<p class="muted small notice">
			Le serveur est créé avec <code>online-mode=false</code> : il doit rester joignable uniquement depuis le réseau
			privé, derrière Velocity.
		</p>

		<div class="row actions">
			<button class="primary" type="submit" disabled={submitting || !agentId || !version || !eula}>
				{submitting ? 'Création…' : 'Créer le serveur'}
			</button>
			<a class="btn" href="/">Annuler</a>
		</div>
	</form>
{/if}

<style>
	.page-head .label {
		margin-bottom: 6px;
	}
	.alert {
		margin: 0 0 14px;
	}
	.form {
		max-width: 820px;
	}
	.cols.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0 17px;
	}
	.hint {
		margin: 6px 0 0;
	}
	.options {
		display: flex;
		flex-direction: column;
		gap: 4px;
		margin-bottom: 14px;
	}
	.options :global(.switch-row:last-child) {
		margin-bottom: 0;
	}
	.notice {
		margin-bottom: 17px;
	}
	.actions {
		gap: 14px;
	}
	@media (max-width: 640px) {
		.cols.two {
			grid-template-columns: 1fr;
		}
	}
</style>
