<script lang="ts">
	import { onMount } from 'svelte';
	import Slider from '#lib/components/Slider.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { get, post, errorMessage } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { velocityFlags } from '#lib/format.ts';
	import type { Agent, Server } from '#lib/types.ts';

	/** Création du proxy Velocity (un seul par panel). */
	let { oncreated }: { oncreated: (s: Server) => void } = $props();

	let agents = $state<Agent[]>([]);
	let servers = $state<Server[]>([]);
	let versions = $state<string[]>([]);
	let versionsError = $state('');
	let loadingVersions = $state(true);

	const memOptions = [512, 768, 1024, 1536, 2048, 3072, 4096];
	let name = $state('Velocity');
	let agentId = $state('');
	let version = $state('');
	let port = $state(25565);
	let memIdx = $state(memOptions.indexOf(1024));
	const memory = $derived(memOptions[memIdx]);
	let flags = $state(true);
	let error = $state('');
	let submitting = $state(false);
	let portTouched = false;

	const isOnline = (a: Agent) => live.agents[a.id]?.online ?? a.live.online;

	onMount(async () => {
		try {
			[agents, servers] = await Promise.all([get<Agent[]>('/api/agents'), get<Server[]>('/api/servers')]);
			agentId = agents.find(isOnline)?.id ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
		try {
			versions = await get<string[]>('/api/versions/velocity');
			version = versions[0] ?? '';
		} catch (e) {
			versionsError = errorMessage(e);
		} finally {
			loadingVersions = false;
		}
	});

	// Port suggéré : 25565, ou le premier port libre sur la machine choisie.
	$effect(() => {
		const used = new Set(servers.filter((s) => s.agent_id === agentId).map((s) => s.port));
		if (portTouched) return;
		let p = 25565;
		while (used.has(p)) p++;
		port = p;
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		submitting = true;
		error = '';
		try {
			const s = await post<Server>('/api/servers', {
				agent_id: agentId,
				name,
				type: 'velocity',
				mc_version: version,
				memory_mb: memory,
				port,
				jvm_flags: flags ? velocityFlags : [],
				accept_eula: false
			});
			oncreated(s);
		} catch (err) {
			error = errorMessage(err);
		} finally {
			submitting = false;
		}
	}
</script>

<form class="panel form" onsubmit={submit}>
	<span class="label">Installer le proxy</span>
	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}

	<div class="cols two">
		<div class="field">
			<label for="v-name">Nom</label>
			<input id="v-name" bind:value={name} maxlength="48" required />
		</div>
		<div class="field">
			<label for="v-agent">Machine</label>
			{#if agents.length === 0}
				<p class="muted small">Aucune machine. <a href="/admin/agents">Enrôler une machine</a></p>
			{:else}
				<select id="v-agent" bind:value={agentId} required>
					{#each agents as a (a.id)}
						<option value={a.id} disabled={!isOnline(a)}>{a.name}{isOnline(a) ? '' : ' (hors ligne)'}</option>
					{/each}
				</select>
			{/if}
		</div>
		<div class="field">
			<label for="v-version">Version de Velocity</label>
			{#if versionsError}
				<input id="v-version" bind:value={version} required placeholder="ex. 3.5.1" />
				<p class="muted small hint">Liste indisponible ({versionsError}) — saisir la version.</p>
			{:else}
				<select id="v-version" bind:value={version} required disabled={loadingVersions}>
					{#each versions as v (v)}<option value={v}>{v}</option>{/each}
				</select>
			{/if}
		</div>
		<div class="field">
			<label for="v-port">Port public</label>
			<input
				id="v-port"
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
		<label for="v-mem">Mémoire (heap Java)</label>
		<Slider id="v-mem" bind:value={memIdx} min={0} max={memOptions.length - 1} display={memory >= 1024 ? `${memory / 1024} Go` : `${memory} Mo`} />
	</div>

	<div class="well options">
		<Switch id="v-flags" bind:checked={flags}>Flags JVM recommandés pour Velocity</Switch>
	</div>

	<p class="muted small notice">
		Velocity écoute sur <strong>toutes les interfaces</strong> de la machine, port {port} : c'est le seul service à
		ouvrir sur Internet. Il est installé avec le forwarding moderne et un secret généré ; déclarez ensuite les
		serveurs dans l'onglet Configuration.
	</p>

	<div class="row">
		<button class="primary" type="submit" disabled={submitting || !agentId || !version}>
			{submitting ? 'Installation…' : 'Installer Velocity'}
		</button>
	</div>
</form>

<style>
	.form {
		max-width: 820px;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.alert,
	.field {
		margin: 0;
	}
	.cols.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px 17px;
	}
	.hint {
		margin: 6px 0 0;
	}
	.options :global(.switch-row) {
		margin-bottom: 0;
	}
	.notice {
		margin: 0;
	}
	@media (max-width: 640px) {
		.cols.two {
			grid-template-columns: 1fr;
		}
	}
</style>
