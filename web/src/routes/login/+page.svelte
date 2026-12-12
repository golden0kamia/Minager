<script lang="ts">
	import { goto } from '$app/navigation';
	import { auth } from '#lib/auth.svelte.ts';
	import { post, errorMessage } from '#lib/api.ts';
	import type { User } from '#lib/types.ts';

	let username = $state('');
	let password = $state('');
	let error = $state('');
	let loading = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		loading = true;
		error = '';
		try {
			const res = await post<{ user: User; csrf: string }>('/api/auth/login', { username, password });
			auth.user = res.user;
			auth.csrf = res.csrf;
			auth.ready = true;
			await goto('/');
		} catch (err) {
			error = errorMessage(err);
		} finally {
			loading = false;
		}
	}
</script>

<div class="wrap">
	<form class="card" onsubmit={submit}>
		<h1 class="row"><img src="/favicon.svg" alt="" width="28" height="28" /> Minager</h1>
		<p class="muted small">Gestion des serveurs Minecraft</p>
		{#if error}<div class="error">{error}</div>{/if}
		<div class="field">
			<label for="u">Utilisateur</label>
			<input id="u" bind:value={username} autocomplete="username" required />
		</div>
		<div class="field">
			<label for="p">Mot de passe</label>
			<input id="p" type="password" bind:value={password} autocomplete="current-password" required />
		</div>
		<button class="primary" type="submit" disabled={loading}>{loading ? 'Connexion…' : 'Se connecter'}</button>
	</form>
</div>

<style>
	.wrap {
		min-height: 100vh;
		display: grid;
		place-items: center;
		padding: 1rem;
	}
	form {
		width: 100%;
		max-width: 360px;
	}
	button {
		width: 100%;
		justify-content: center;
	}
</style>
