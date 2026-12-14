<script lang="ts">
	import { onMount } from 'svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { get, post, patch, del, errorMessage } from '#lib/api.ts';
	import { auth, can, roleLabels } from '#lib/auth.svelte.ts';
	import { fmtDate } from '#lib/format.ts';
	import type { Role, User } from '#lib/types.ts';

	let users = $state<User[]>([]);
	let error = $state('');
	let info = $state('');
	let username = $state('');
	let password = $state('');
	let role = $state<Role>('viewer');

	async function load() {
		try {
			users = await get<User[]>('/api/users');
		} catch (e) {
			error = errorMessage(e);
		}
	}
	onMount(load);

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = info = '';
		try {
			await post('/api/users', { username, password, role });
			info = `Utilisateur « ${username} » créé.`;
			username = '';
			password = '';
			await load();
		} catch (err) {
			error = errorMessage(err);
		}
	}

	async function setRole(u: User, r: Role) {
		error = info = '';
		try {
			await patch(`/api/users/${u.id}`, { role: r });
			await load();
		} catch (e) {
			error = errorMessage(e);
			await load();
		}
	}

	async function resetPassword(u: User) {
		const pw = prompt(`Nouveau mot de passe pour « ${u.username} » (10 caractères minimum) :`);
		if (!pw) return;
		error = info = '';
		try {
			await patch(`/api/users/${u.id}`, { password: pw });
			info = `Mot de passe de « ${u.username} » modifié ; ses sessions ont été fermées.`;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function remove(u: User) {
		if (!confirm(`Supprimer « ${u.username} » ?`)) return;
		error = info = '';
		try {
			await del(`/api/users/${u.id}`);
			await load();
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<div class="page-head">
	<div>
		<span class="label">Administration</span>
		<h1>Utilisateurs</h1>
	</div>
</div>

{#if !can('admin')}
	<p class="alert"><span class="led rec"></span><span>Réservé aux administrateurs.</span></p>
{:else}
	{#if error}<p class="alert" role="alert"><span class="led rec"></span><span>{error}</span></p>{/if}
	{#if info}<p class="alert" role="status"><span class="led ok"></span><span>{info}</span></p>{/if}

	<form class="panel add" onsubmit={create}>
		<div>
			<label for="nu-name">Nom d'utilisateur</label>
			<input id="nu-name" bind:value={username} autocomplete="off" required />
		</div>
		<div>
			<label for="nu-pw">Mot de passe (10+ caractères)</label>
			<input id="nu-pw" bind:value={password} type="password" autocomplete="new-password" required minlength="10" />
		</div>
		<div>
			<label for="nu-role">Rôle</label>
			<select id="nu-role" bind:value={role}>
				{#each Object.entries(roleLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
			</select>
		</div>
		<button class="primary" type="submit"><Icon name="plus" size={18} />Créer</button>
	</form>

	<section class="panel">
		<div class="table-wrap">
			<table>
				<thead>
					<tr><th>Utilisateur</th><th>Rôle</th><th class="hide-mobile">Créé le</th><th><span class="sr-only">Actions</span></th></tr>
				</thead>
				<tbody>
					{#each users as u (u.id)}
						<tr>
							<td>
								<span class="uname">{u.username}</span>
								{#if u.id === auth.user?.id}<span class="value muted"> (vous)</span>{/if}
							</td>
							<td>
								<select
									value={u.role}
									aria-label="Rôle de {u.username}"
									onchange={(e) => setRole(u, e.currentTarget.value as Role)}
									disabled={u.id === auth.user?.id}
								>
									{#each Object.entries(roleLabels) as [k, v] (k)}<option value={k}>{v}</option>{/each}
								</select>
							</td>
							<td class="hide-mobile value muted">{fmtDate(u.created_at)}</td>
							<td class="actions">
								<button
									class="round sm"
									onclick={() => resetPassword(u)}
									aria-label="Changer le mot de passe de {u.username}"
									title="Mot de passe"
								>
									<Icon name="key" />
								</button>
								<button
									class="round sm"
									onclick={() => remove(u)}
									disabled={u.id === auth.user?.id}
									aria-label="Supprimer {u.username}"
									title="Supprimer"
								>
									<span class={u.id === auth.user?.id ? '' : 'icon-danger'}><Icon name="trash" /></span>
								</button>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
	<p class="muted small">
		Administrateur : tout. Modérateur : console, démarrage/arrêt, joueurs, lancement de sauvegardes. Lecture seule :
		consultation.
	</p>
{/if}

<style>
	.page-head .label {
		margin-bottom: 6px;
	}
	.alert {
		margin: 0;
	}
	.add {
		display: grid;
		grid-template-columns: 1fr 1fr minmax(180px, 0.7fr) auto;
		gap: 24px;
		align-items: end;
	}
	.add label {
		white-space: nowrap;
	}
	td select {
		width: auto;
		min-width: 180px;
	}
	.uname {
		font-size: 17px;
	}
	.actions {
		text-align: right;
		white-space: nowrap;
	}
	.actions button {
		display: inline-flex;
	}
	.actions button + button {
		margin-left: 16px;
	}
	p.muted {
		margin: 0;
	}
	@media (max-width: 980px) {
		.add {
			grid-template-columns: 1fr;
		}
	}
</style>
