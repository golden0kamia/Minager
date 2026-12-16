<script lang="ts">
	import { goto } from '$app/navigation';
	import StatusBadge from './StatusBadge.svelte';
	import Icon from './Icon.svelte';
	import { can } from '#lib/auth.svelte.ts';
	import { post, del, errorMessage } from '#lib/api.ts';
	import { fmtMB, typeLabels } from '#lib/format.ts';
	import type { Live, Server } from '#lib/types.ts';

	let { server, lv, onerror }: { server: Server; lv: Live; onerror: (msg: string) => void } = $props();

	let pending = $state('');
	const running = $derived(lv.status === 'running' || lv.status === 'starting');
	const busy = $derived(['installing', 'starting', 'stopping', 'unknown'].includes(lv.status) || !!pending);

	async function act(a: string) {
		if (a === 'kill' && !confirm('Tuer le processus sans sauvegarde ?')) return;
		pending = a;
		onerror('');
		try {
			await post(`/api/servers/${server.id}/${a}`);
		} catch (e) {
			onerror(errorMessage(e));
		} finally {
			pending = '';
		}
	}

	async function remove() {
		const typed = prompt(
			`Supprimer « ${server.name} » ? Le conteneur est supprimé et les données sont déplacées dans le dossier .deleted de la machine.\n\nTapez le nom du serveur pour confirmer :`
		);
		if (typed !== server.name) return;
		try {
			await del(`/api/servers/${server.id}`);
			await goto('/');
		} catch (e) {
			const msg = errorMessage(e);
			if (confirm(`${msg}\n\nSupprimer uniquement l'enregistrement dans le panel ?`)) {
				try {
					await del(`/api/servers/${server.id}?force=true`);
					await goto('/');
				} catch (e2) {
					onerror(errorMessage(e2));
				}
			}
		}
	}
</script>

<section class="panel hero">
	<div class="info">
		<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
		<span class="label">{typeLabels[server.type]} {server.mc_version}</span>
		<h1>{server.name}</h1>
		<StatusBadge status={lv.status} title={lv.message} />
		<p class="value muted meta">
			{server.agent_name} · port {server.port} · heap {fmtMB(server.memory_mb)}
		</p>
	</div>
	{#if can('moderator')}
		<div class="controls" role="group" aria-label="Commandes du serveur">
			<div class="control">
				<button
					class="round main"
					class:on={running}
					aria-label={running ? 'Arrêter le serveur' : 'Démarrer le serveur'}
					disabled={running ? busy && lv.status !== 'starting' : busy}
					onclick={() => act(running ? 'stop' : 'start')}
				>
					<Icon name="power" size={22} />
				</button>
				<span class="label" aria-hidden="true">{running ? 'Arrêter' : 'Démarrer'}</span>
			</div>
			<div class="control">
				<button class="round" aria-label="Redémarrer" disabled={lv.status !== 'running' || !!pending} onclick={() => act('restart')}>
					<Icon name="restart" />
				</button>
				<span class="label" aria-hidden="true">Redém.</span>
			</div>
			{#if running}
				<div class="control">
					<button class="round" aria-label="Tuer le processus" disabled={!!pending} onclick={() => act('kill')}>
						<span class="icon-danger"><Icon name="zap" /></span>
					</button>
					<span class="label" aria-hidden="true">Tuer</span>
				</div>
			{/if}
			{#if can('admin')}
				<div class="control">
					<button class="round" aria-label="Supprimer le serveur" onclick={remove}>
						<span class="icon-danger"><Icon name="trash" /></span>
					</button>
					<span class="label" aria-hidden="true">Suppr.</span>
				</div>
			{/if}
		</div>
	{/if}
</section>

<style>
	.hero {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 17px 24px;
	}
	.info {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 6px;
		min-width: 0;
	}
	.info .stripes {
		margin-bottom: 6px;
	}
	.info h1 {
		overflow-wrap: anywhere;
	}
	.meta {
		margin: 0;
	}
	@media (max-width: 640px) {
		.hero .controls {
			width: 100%;
			justify-content: space-between;
			gap: 7px;
		}
	}
</style>
