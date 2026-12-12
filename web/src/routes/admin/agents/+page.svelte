<script lang="ts">
	import { get, post, del, errorMessage } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { can } from '#lib/auth.svelte.ts';
	import { fmtDate, fmtMB, fmtPct } from '#lib/format.ts';
	import type { Agent } from '#lib/types.ts';

	let agents = $state<Agent[]>([]);
	let error = $state('');
	let name = $state('');
	let token = $state<{ name: string; token: string; hours: number } | null>(null);
	let copied = $state(false);

	async function load() {
		try {
			agents = await get<Agent[]>('/api/agents');
		} catch (e) {
			error = errorMessage(e);
		}
	}

	// recharge quand une machine se connecte (infos du hello)
	$effect(() => {
		void Object.keys(live.agents).length;
		void Object.values(live.agents).filter((a) => a.online).length;
		load();
	});

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const r = await post<{ id: string; token: string; expires_in_hours: number }>('/api/agents', { name });
			token = { name, token: r.token, hours: r.expires_in_hours };
			name = '';
			await load();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	async function regen(a: Agent) {
		if (a.enrolled && !confirm(`Générer un nouveau jeton pour « ${a.name} » ? Le certificat actuel sera révoqué lors du prochain enrôlement.`)) return;
		try {
			const r = await post<{ token: string; expires_in_hours: number }>(`/api/agents/${a.id}/token`);
			token = { name: a.name, token: r.token, hours: r.expires_in_hours };
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function remove(a: Agent) {
		if (!confirm(`Supprimer la machine « ${a.name} » ? Son certificat ne sera plus accepté.`)) return;
		try {
			await del(`/api/agents/${a.id}`);
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function copy(text: string) {
		await navigator.clipboard.writeText(text);
		copied = true;
		setTimeout(() => (copied = false), 1500);
	}

	const liveOf = (a: Agent) => live.agents[a.id] ?? a.live;
	const releasesURL = 'https://github.com/golden0kamia/Minager/releases/latest';
</script>

<h1>Machines</h1>
{#if error}<div class="error">{error}</div>{/if}

{#if token}
	{@const install = `sh install-agent.sh --token '${token.token}'`}
	<div class="notice">
		<strong>Jeton d'enrôlement pour « {token.name} »</strong> — usage unique, valable {token.hours} h.
		<p class="small">
			Sur la machine (Linux avec Podman), en utilisateur normal, dans le dossier où se trouvent
			<code>install-agent.sh</code>, <code>minager-agent_linux_&lt;arch&gt;.tar.gz</code> et <code>SHA256SUMS</code>
			(<a href={releasesURL} target="_blank" rel="noreferrer">release GitHub</a>) — installe l'agent, l'enrôle et le
			démarre. Ajouter <code>--bind-addr &lt;IP privée&gt;</code> pour publier les serveurs sur le réseau privé.
		</p>
		<pre class="mono small">{install}</pre>
		<details class="small">
			<summary>Agent déjà installé</summary>
			<pre class="mono">minager-agent enroll --token '{token.token}'
systemctl --user restart minager-agent</pre>
		</details>
		<div class="row">
			<button class="small" onclick={() => copy(install)}>{copied ? 'Copié ✓' : 'Copier la commande'}</button>
			<button class="small" onclick={() => (token = null)}>Fermer</button>
		</div>
	</div>
{/if}

{#if can('admin')}
	<form class="row card add" onsubmit={create}>
		<input bind:value={name} placeholder="Nom de la nouvelle machine (ex. node-1)" maxlength="48" required />
		<button class="primary" type="submit">Ajouter une machine</button>
	</form>
{/if}

<div class="grid">
	{#each agents as a (a.id)}
		{@const l = liveOf(a)}
		<article class="card">
			<header class="row">
				<strong>{a.name}</strong>
				<span class="spacer"></span>
				<span class="state small" class:on={l.online}>
					● {l.online ? 'En ligne' : a.enrolled ? 'Hors ligne' : 'En attente d’enrôlement'}
				</span>
			</header>
			{#if a.enrolled}
				<p class="muted small">
					{a.hostname || '—'} · {a.os}/{a.arch} · {a.cpus} CPU · {fmtMB(a.mem_total_mb)} · runtime {a.runtime || '—'} · agent {a.agent_version || '—'}
				</p>
			{/if}
			{#if l.online && l.host}
				<dl class="host">
					<div><dt>CPU</dt><dd>{fmtPct(l.host.cpu_percent)}</dd></div>
					<div><dt>RAM</dt><dd>{fmtMB(l.host.mem_used_mb)} / {fmtMB(l.host.mem_total_mb)}</dd></div>
					<div><dt>Disque</dt><dd>{l.host.disk_used_gb.toFixed(0)} / {l.host.disk_total_gb.toFixed(0)} Go</dd></div>
					<div><dt>Charge</dt><dd>{l.host.load1.toFixed(2)}</dd></div>
				</dl>
			{:else if !l.online && a.last_seen}
				<p class="muted small">Vu pour la dernière fois : {fmtDate(a.last_seen)}</p>
			{/if}
			{#if can('admin')}
				<footer class="row">
					<button class="small" onclick={() => regen(a)}>{a.enrolled ? 'Ré-enrôler' : 'Nouveau jeton'}</button>
					<span class="spacer"></span>
					<button class="small danger" onclick={() => remove(a)}>Supprimer</button>
				</footer>
			{/if}
		</article>
	{:else}
		<p class="muted">Aucune machine enregistrée.</p>
	{/each}
</div>

<style>
	.add {
		margin-bottom: 1rem;
		flex-wrap: nowrap;
	}
	.add input {
		flex: 1;
	}
	.add button {
		white-space: nowrap;
	}
	pre {
		background: var(--bg);
		padding: 0.6rem;
		border-radius: 6px;
		overflow-x: auto;
		white-space: pre-wrap;
		word-break: break-all;
	}
	.state {
		color: var(--muted);
	}
	.state.on {
		color: var(--accent);
	}
	.host {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 0.5rem;
		margin: 0.5rem 0;
	}
	dt {
		font-size: 0.75rem;
		color: var(--muted);
	}
	dd {
		margin: 0;
		font-weight: 600;
		font-size: 0.9rem;
	}
	article {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}
	footer {
		margin-top: auto;
		padding-top: 0.5rem;
	}
</style>
