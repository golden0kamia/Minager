<script lang="ts">
	import { goto } from '$app/navigation';
	import { post, errorMessage } from '#lib/api.ts';
	import { auth, roleLabels } from '#lib/auth.svelte.ts';

	let current = $state('');
	let next = $state('');
	let confirmPw = $state('');
	let error = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (next !== confirmPw) {
			error = 'Les mots de passe ne correspondent pas.';
			return;
		}
		try {
			await post('/api/auth/password', { current, new: next });
			// toutes les sessions sont fermées : reconnexion
			auth.user = null;
			await goto('/login');
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<h1>Mon compte</h1>
{#if auth.user}
	<p class="muted">{auth.user.username} · {roleLabels[auth.user.role]}</p>
{/if}

<form class="card form" onsubmit={submit}>
	<h2>Changer le mot de passe</h2>
	{#if error}<div class="error">{error}</div>{/if}
	<div class="field">
		<label for="cur">Mot de passe actuel</label>
		<input id="cur" type="password" bind:value={current} autocomplete="current-password" required />
	</div>
	<div class="field">
		<label for="new">Nouveau mot de passe (10 caractères minimum)</label>
		<input id="new" type="password" bind:value={next} autocomplete="new-password" minlength="10" required />
	</div>
	<div class="field">
		<label for="conf">Confirmation</label>
		<input id="conf" type="password" bind:value={confirmPw} autocomplete="new-password" required />
	</div>
	<button class="primary" type="submit">Enregistrer</button>
</form>

<style>
	.form {
		max-width: 420px;
	}
</style>
