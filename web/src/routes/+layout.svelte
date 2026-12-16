<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import { auth, can, roleLabels } from '#lib/auth.svelte.ts';
	import { live } from '#lib/live.svelte.ts';
	import { theme } from '#lib/theme.svelte.ts';
	import { get, post } from '#lib/api.ts';
	import type { User } from '#lib/types.ts';

	let { children } = $props();
	let menuOpen = $state(false);

	onMount(async () => {
		theme.init();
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
			{ href: '/velocity', label: 'Velocity', show: true },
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
	<div class="container deck-wrap">
		<header class="panel deck">
			<a class="brand" href="/" aria-label="Minager — accueil">
				<span class="logo" aria-hidden="true">
					<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 18V6l7 6 7-6v12" /></svg>
				</span>
				<span class="brand-text">
					<span class="brand-name">Minager</span>
					<span class="stripes" aria-hidden="true"><span></span><span></span><span></span></span>
				</span>
			</a>

			<nav class="links" class:open={menuOpen} id="main-nav" aria-label="Navigation principale">
				{#each links as l (l.href)}
					<a
						href={l.href}
						class="btn compact"
						aria-current={active(l.href) ? 'page' : undefined}
						onclick={() => (menuOpen = false)}>{l.label}</a
					>
				{/each}
			</nav>

			<div class="tools">
				<span class="conn" title={live.connected ? 'Temps réel connecté' : 'Reconnexion…'}>
					<span class="led {live.connected ? 'ok' : 'rec blink'}"></span>
					<span class="label">{live.connected ? 'Temps réel' : 'Hors ligne'}</span>
				</span>
				<a href="/account" class="btn compact user" aria-current={page.url.pathname === '/account' ? 'page' : undefined}>
					<Icon name="user" size={16} />
					<span class="user-text">{auth.user.username}<span class="value muted">{roleLabels[auth.user.role]}</span></span>
				</a>
				<button
					class="round sm"
					onclick={() => theme.toggle()}
					aria-label={theme.mode === 'dark' ? 'Passer au thème clair' : 'Passer au thème sombre'}
					title={theme.mode === 'dark' ? 'Thème clair' : 'Thème sombre'}
				>
					<Icon name={theme.mode === 'dark' ? 'sun' : 'moon'} />
				</button>
				<button class="round sm" onclick={logout} aria-label="Déconnexion" title="Déconnexion">
					<Icon name="logout" />
				</button>
				<button
					class="round sm burger"
					aria-label="Menu"
					aria-expanded={menuOpen}
					aria-controls="main-nav"
					onclick={() => (menuOpen = !menuOpen)}
				>
					<Icon name={menuOpen ? 'x' : 'menu'} />
				</button>
			</div>
		</header>
	</div>
	<main class="container">
		{@render children()}
	</main>
{:else}
	<p class="container muted">Chargement…</p>
{/if}

<style>
	.deck-wrap {
		padding-bottom: 0;
	}
	.deck {
		display: flex;
		align-items: center;
		gap: 10px 14px;
		padding: 10px 12px 10px 10px;
		flex-wrap: nowrap;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 8px;
		color: var(--text);
		text-decoration: none;
		min-height: 36px;
	}
	.logo {
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: 50%;
		background: var(--screen);
		color: var(--accent);
		box-shadow: var(--screen-shadow);
	}
	.brand-text {
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.brand-name {
		font-size: 18px;
		line-height: 1;
		letter-spacing: 0.04em;
	}
	.brand .stripes {
		width: 40px;
		gap: 2px;
	}
	.brand .stripes > span {
		height: 2px;
	}
	.links {
		display: flex;
		align-items: center;
		gap: 10px;
		flex: 1;
	}
	.tools {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.conn {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
	.conn .label {
		font-size: 11px;
		white-space: nowrap;
	}
	.user {
		text-transform: none;
		letter-spacing: 0;
		font-size: 13px;
	}
	.user-text {
		display: inline-flex;
		align-items: baseline;
		gap: 6px;
	}
	.user-text .value {
		font-size: 11px;
	}
	.burger {
		display: none;
	}
	@media (max-width: 1440px) {
		.conn .label,
		.user-text .value {
			display: none;
		}
	}
	@media (max-width: 1100px) {
		.deck {
			justify-content: space-between;
			flex-wrap: wrap;
		}
		.burger {
			display: inline-flex;
		}
		.links {
			display: none;
			order: 10;
			flex-basis: 100%;
			flex-direction: column;
			align-items: stretch;
			padding: 6px 4px 4px;
		}
		.links.open {
			display: flex;
		}
	}
	@media (max-width: 560px) {
		.user-text,
		.brand .stripes {
			display: none;
		}
		.tools {
			gap: 7px;
		}
		.user {
			width: 32px;
			padding: 0;
			border-radius: 50%;
			box-shadow: var(--relief-sm);
		}
		.user[aria-current='page'] {
			box-shadow: var(--hollow);
		}
	}
</style>
