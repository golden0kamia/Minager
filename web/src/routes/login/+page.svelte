<script lang="ts">
	import { goto } from '$app/navigation';
	import Icon from '#lib/components/Icon.svelte';
	import { auth } from '#lib/auth.svelte.ts';
	import { theme } from '#lib/theme.svelte.ts';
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
	<button
		class="round sm theme"
		onclick={() => theme.toggle()}
		aria-label={theme.mode === 'dark' ? 'Passer au thème clair' : 'Passer au thème sombre'}
	>
		<Icon name={theme.mode === 'dark' ? 'sun' : 'moon'} />
	</button>

	<form class="panel" onsubmit={submit}>
		<div class="screen head">
			<div class="stripes" aria-hidden="true"><span></span><span></span><span></span></div>
			<div>
				<h1>Minager</h1>
				<p class="label">Gestion des serveurs Minecraft</p>
			</div>
			<span class="led {loading ? 'mustard blink' : error ? 'rec' : 'ok'}" aria-hidden="true"></span>
		</div>

		{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}

		<div class="field">
			<label for="u">Utilisateur</label>
			<input id="u" bind:value={username} autocomplete="username" required />
		</div>
		<div class="field">
			<label for="p">Mot de passe</label>
			<input id="p" type="password" bind:value={password} autocomplete="current-password" required />
		</div>
		<button class="primary submit" type="submit" disabled={loading}>{loading ? 'Connexion…' : 'Se connecter'}</button>
	</form>
</div>

<style>
	.wrap {
		position: relative;
		min-height: 100vh;
		display: grid;
		place-items: center;
		padding: var(--page-pad);
	}
	.theme {
		position: absolute;
		top: 24px;
		right: 24px;
	}
	form {
		width: 100%;
		max-width: 440px;
		display: flex;
		flex-direction: column;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 12px;
		margin-bottom: 19px;
		padding: 12px 13px;
	}
	.head h1 {
		font-size: 30px;
		color: var(--scr-text);
	}
	.head .label {
		margin: 4px 0 0;
		font-size: 11px;
	}
	.head .led {
		margin-left: auto;
		align-self: flex-start;
	}
	.alert {
		margin: 0 0 14px;
	}
	.submit {
		width: 100%;
		margin-top: 6px;
	}
	@media (max-width: 860px) {
		.head h1 {
			font-size: 24px;
		}
	}
</style>
