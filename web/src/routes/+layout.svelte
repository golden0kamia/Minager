<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { auth, can, roleLabels } from '#lib/auth.svelte.ts';
	import { live } from '#lib/live.svelte.ts';
	import { get, post } from '#lib/api.ts';
	import type { User } from '#lib/types.ts';

	let { children } = $props();
	let menuOpen = $state(false);

	onMount(async () => {
		try {
			const me = await get<{ user: User; csrf: string }>('/api/auth/me');
			auth.user = me.user;
			auth.csrf = me.csrf;
		} catch {
			/* api() redirige vers /login si 401 */
		}
		auth.ready = true;
		if (!auth.user && page.url.pathname !== '/login') await goto('/login');
	});

	// WebSocket temps réel actif tant qu'une session est ouverte.
	$effect(() => {
		if (auth.user) live.start();
		else live.stop();
	});

	async function logout() {
		try {
			await post('/api/auth/logout');
		} catch {
			/* ignore */
		}
		auth.user = null;
		auth.csrf = '';
		await goto('/login');
	}

	const links = $derived(
		[
			{ href: '/', label: 'Serveurs', show: true },
			{ href: '/servers/new', label: 'Nouveau serveur', show: can('admin') },
			{ href: '/admin/agents', label: 'Machines', show: true },
			{ href: '/admin/users', label: 'Utilisateurs', show: can('admin') }
		].filter((l) => l.show)
	);

	function active(href: string) {
		const p = page.url.pathname;
		return href === '/' ? p === '/' || (p.startsWith('/servers/') && p !== '/servers/new') : p.startsWith(href);
	}
</script>

{#if page.url.pathname === '/login'}
	{@render children()}
{:else if auth.ready && auth.user}
	<nav>
		<div class="container row navrow">
			<a class="brand" href="/">
				<img src="/favicon.svg" alt="" width="24" height="24" />
				Minager
			</a>
			<button class="burger" aria-label="Menu" onclick={() => (menuOpen = !menuOpen)}>☰</button>
			<div class="links" class:open={menuOpen}>
				{#each links as l (l.href)}
					<a href={l.href} class:active={active(l.href)} onclick={() => (menuOpen = false)}>{l.label}</a>
				{/each}
				<span class="spacer"></span>
				<span class="conn small" class:ok={live.connected} title={live.connected ? 'Temps réel connecté' : 'Reconnexion…'}>
					● {live.connected ? 'Temps réel' : 'Hors ligne'}
				</span>
				<a href="/account" class="small user" onclick={() => (menuOpen = false)}>
					{auth.user.username} <span class="muted">({roleLabels[auth.user.role]})</span>
				</a>
				<button class="small" onclick={logout}>Déconnexion</button>
			</div>
		</div>
	</nav>
	<main class="container">
		{@render children()}
	</main>
{:else}
	<p class="container muted">Chargement…</p>
{/if}

<style>
	nav {
		background: var(--bg-2);
		border-bottom: 1px solid var(--border);
		position: sticky;
		top: 0;
		z-index: 10;
	}
	.navrow {
		padding-top: 0.6rem;
		padding-bottom: 0.6rem;
		flex-wrap: nowrap;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 700;
		color: var(--text);
		margin-right: 1rem;
	}
	.links {
		display: flex;
		align-items: center;
		gap: 0.25rem 1rem;
		flex: 1;
	}
	.links a {
		color: var(--muted);
	}
	.links a.active,
	.links a:hover {
		color: var(--text);
		text-decoration: none;
	}
	.conn {
		color: var(--red);
	}
	.conn.ok {
		color: var(--accent);
	}
	.user {
		white-space: nowrap;
	}
	.burger {
		display: none;
		margin-left: auto;
	}
	@media (max-width: 860px) {
		.burger {
			display: inline-flex;
		}
		.links {
			display: none;
			position: absolute;
			top: 100%;
			left: 0;
			right: 0;
			flex-direction: column;
			align-items: stretch;
			background: var(--bg-2);
			border-bottom: 1px solid var(--border);
			padding: 0.75rem 1rem;
		}
		.links.open {
			display: flex;
		}
		.links .spacer {
			display: none;
		}
	}
</style>
