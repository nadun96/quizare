<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, safeNext, withBusyRetry } from '$lib/api';
	import { auth, type User } from '$lib/session.svelte';
	import { t } from '$lib/i18n/i18n.svelte';

	let name = $state('');
	let email = $state('');
	let username = $state('');
	let password = $state('');
	let role = $state<'student' | 'teacher'>('student');
	let errors = $state<Record<string, string>>({});
	let message = $state('');
	let busy = $state(false);
	const next = $derived(page.url.searchParams.get('next'));

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		errors = {};
		message = '';
		try {
			const u = await withBusyRetry(() => api.post<User>('/api/auth/register', { name, email, username, password, role }));
			if (u.status === 'pending_approval') {
				message = t('auth.pendingTeacher');
				return;
			}
			auth.user = u;
			goto(safeNext(next, auth.home()));
		} catch (err) {
			if (err instanceof ApiError) errors = Object.keys(err.fields).length ? err.fields : { _: err.message };
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{tr("Create an account · Classroom Quiz")}</title><meta name="description" content="Create a free Classroom Quiz account as a student or a teacher." /></svelte:head>


<div class="narrow">
	<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" onsubmit={submit}>
		<h1>{t('auth.createAccount')}</h1>
		{#if message}<p class="alert alert-soft alert-success">{message}</p>{/if}
		<fieldset class="row" style="border:none;padding:0">
			<legend class="sr-only">{t('auth.iAm')}</legend>
			<label class="row" style="font-weight:400"><input class="radio" type="radio" bind:group={role} value="student" /> {t('auth.student')}</label>
			<label class="row" style="font-weight:400"><input class="radio" type="radio" bind:group={role} value="teacher" /> {t('auth.teacher')}</label>
		</fieldset>
		<div>
			<label for="name">{t('auth.fullName')}</label><input class="input w-full" id="name" autocomplete="name" bind:value={name} required />
			<p class="small muted m-0">{tr("The name on your result sheets.")}</p>
			{#if errors.name}<p class="field-error">{errors.name}</p>{/if}
		</div>
		<div>
			<label for="username">{tr("Username")} <span class="muted font-normal">{tr("(optional)")}</span></label><input class="input w-full" id="username" autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="30" bind:value={username} aria-describedby="username-h" />
			<p class="small muted m-0" id="username-h">{tr("Yours alone, to log in with instead of your email. Leave it empty to get one from your name.")}</p>
			{#if errors.username}<p class="field-error">{errors.username}</p>{/if}
		</div>
		<div>
			<label for="email">{t('common.email')}</label><input class="input w-full" id="email" type="email" autocomplete="email" bind:value={email} required />
			{#if errors.email}<p class="field-error">{errors.email}</p>{/if}
		</div>
		<div>
			<label for="pw">{t('auth.passwordMin')}</label>
			<input class="input w-full" id="pw" type="password" autocomplete="new-password" minlength="8" bind:value={password} required />
			{#if errors.password}<p class="field-error">{errors.password}</p>{/if}
		</div>
		{#if errors._}<p class="alert alert-soft alert-error">{errors._}</p>{/if}
		<button class="btn btn-primary" disabled={busy}>{busy ? t('auth.creating') : t('auth.createAccount')}</button>
		<p class="small">{t('auth.already')} <a href={'/login' + (next ? '?next=' + encodeURIComponent(next) : '')}>{t('auth.login')}</a></p>
	</form>
</div>
