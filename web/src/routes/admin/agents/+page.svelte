<script lang="ts">
	import { get, post, del, errorMessage } from '#lib/api.ts';
	import Icon from '#lib/components/Icon.svelte';
	import Meter from '#lib/components/Meter.svelte';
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
	const pct = (used: number, total: number) => (total ? (100 * used) / total : 0);
	const releasesURL = 'https://github.com/golden0kamia/Minager/releases/latest';
</script>

<div class="page-head">
	<div>
		<span class="label">Infrastructure</span>
		<h1>Machines</h1>
	</div>
</div>

{#if error}<p class="alert"><span class="led rec"></span><span>{error}</span></p>{/if}

{#if token}
	{@const install = `sh install-agent.sh --token '${token.token}'`}
	<section class="panel token" aria-labelledby="token-title">
		<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
		<h2 id="token-title">Jeton d'enrôlement pour « {token.name} »</h2>
		<p class="label">Usage unique · valable {token.hours} h</p>
		<p>
			Sur la machine (Linux avec Podman), en utilisateur normal, dans le dossier où se trouvent
			<code>install-agent.sh</code>, <code>minager-agent_linux_&lt;arch&gt;.tar.gz</code> et <code>SHA256SUMS</code>
			(<a href={releasesURL} target="_blank" rel="noreferrer">release GitHub</a>) — installe l'agent, l'enrôle et le
			démarre. Ajouter <code>--bind-addr &lt;IP privée&gt;</code> pour publier les serveurs sur le réseau privé.
		</p>
		<pre class="screen">{install}</pre>
		<details>
			<summary>Agent déjà installé</summary>
			<pre class="screen">minager-agent enroll --token '{token.token}'
systemctl --user restart minager-agent</pre>
		</details>
		<div class="row">
			<button class="primary" onclick={() => copy(install)} aria-live="polite">
				<Icon name={copied ? 'check' : 'copy'} size={18} />{copied ? 'Copié' : 'Copier la commande'}
			</button>
			<button onclick={() => (token = null)}><Icon name="x" size={18} />Fermer</button>
		</div>
	</section>
{/if}

{#if can('admin')}
	<form class="panel add" onsubmit={create}>
		<div class="grow">
			<label for="agent-name">Nouvelle machine</label>
			<input id="agent-name" bind:value={name} placeholder="Nom (ex. node-1)" maxlength="48" required />
		</div>
		<button class="primary" type="submit"><Icon name="plus" size={18} />Ajouter</button>
	</form>
{/if}

<div class="grid">
	{#each agents as a (a.id)}
		{@const l = liveOf(a)}
		<article class="tile agent">
			<header>
				<h2>{a.name}</h2>
				<span class="state">
					<span class="led {l.online ? 'ok' : a.enrolled ? 'rec' : 'mustard'}"></span>
					{l.online ? 'En ligne' : a.enrolled ? 'Hors ligne' : 'En attente d’enrôlement'}
				</span>
			</header>
			{#if a.enrolled}
				<p class="value muted">
					{a.hostname || '—'} · {a.os}/{a.arch} · {a.cpus} CPU · {fmtMB(a.mem_total_mb)} · {a.runtime || '—'} · agent {a.agent_version || '—'}
				</p>
			{/if}
			{#if l.online && l.host}
				<div class="screen host">
					<Meter label="CPU" value={l.host.cpu_percent} readout={fmtPct(l.host.cpu_percent)} />
					<Meter
						label="RAM"
						value={pct(l.host.mem_used_mb, l.host.mem_total_mb)}
						readout="{fmtMB(l.host.mem_used_mb)} / {fmtMB(l.host.mem_total_mb)}"
					/>
					<Meter
						label="Disque"
						value={pct(l.host.disk_used_gb, l.host.disk_total_gb)}
						readout="{l.host.disk_used_gb.toFixed(0)} / {l.host.disk_total_gb.toFixed(0)} Go"
					/>
					<div class="load">
						<span class="label">Charge 1 min</span>
						<span class="value">{l.host.load1.toFixed(2)}</span>
					</div>
				</div>
			{:else if !l.online && a.last_seen}
				<p class="value muted">Vu pour la dernière fois : {fmtDate(a.last_seen)}</p>
			{/if}
			{#if can('admin')}
				<footer>
					<button class="compact" onclick={() => regen(a)}>
						<Icon name="key" size={18} />{a.enrolled ? 'Ré-enrôler' : 'Nouveau jeton'}
					</button>
					<span class="spacer"></span>
					<button class="round sm" onclick={() => remove(a)} aria-label="Supprimer la machine {a.name}" title="Supprimer">
						<span class="icon-danger"><Icon name="trash" /></span>
					</button>
				</footer>
			{/if}
		</article>
	{:else}
		<p class="muted">Aucune machine enregistrée.</p>
	{/each}
</div>

<style>
	.page-head .label {
		margin-bottom: 6px;
	}
	.alert {
		margin: 0;
	}
	.token {
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	.token h2,
	.token p {
		margin: 0;
	}
	.token pre {
		padding: 16px 18px;
	}
	.token details pre {
		margin-top: 8px;
	}
	.add {
		display: flex;
		align-items: flex-end;
		gap: 24px;
	}
	.add .grow {
		flex: 1;
	}
	.agent {
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	.agent header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		flex-wrap: wrap;
	}
	.agent h2 {
		margin: 0;
		font-size: 24px;
	}
	.agent p {
		margin: 0;
	}
	.state {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		font-family: var(--mono);
		font-size: 13px;
		letter-spacing: 0.14em;
		text-transform: uppercase;
		color: var(--text-muted);
	}
	.host {
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	.load {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
	}
	.load .label {
		font-size: 12px;
	}
	.load .value {
		color: var(--mustard);
	}
	footer {
		display: flex;
		align-items: center;
		gap: 16px;
		margin-top: auto;
	}
	@media (max-width: 560px) {
		.add {
			flex-direction: column;
			align-items: stretch;
		}
	}
</style>
