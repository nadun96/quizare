<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// How you appear (D-201): the username nobody else has, the alias that
	// stands in for your name on boards that don't show names, and an avatar.
	import { onMount } from 'svelte';
	import { ApiError } from '../api';
	import { auth } from '../session.svelte';
	import Avatar from '../ui/Avatar.svelte';
	import { toast } from '../ui/toast.svelte';
	import { loadPersona, persona, savePersona } from './persona.svelte';

	let username = $state('');
	let alias = $state('');
	let errors = $state<Record<string, string>>({});
	let busy = $state(false);
	onMount(async () => {
		await loadPersona();
		reset();
	});
	function reset() {
		username = persona.v?.username ?? '';
		alias = persona.v?.alias ?? '';
	}

	async function save(part: { username?: string; alias?: string; figure?: string }, said: string) {
		errors = {};
		busy = true;
		try {
			await savePersona(part);
			if (part.username !== undefined) username = persona.v?.username ?? '';
			if (part.alias !== undefined) alias = persona.v?.alias ?? '';
			toast(said);
		} catch (err) {
			if (err instanceof ApiError && Object.keys(err.fields).length) errors = err.fields;
			else toast(err instanceof ApiError ? err.message : tr("Could not save"), 'error');
		} finally {
			busy = false;
		}
	}
</script>

{#if persona.v && auth.user}
	<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="ap-h">
		<h2 id="ap-h" class="m-0">{tr("How you appear")}</h2>
		<form class="flex flex-wrap items-end gap-2" onsubmit={(e) => { e.preventDefault(); save({ username }, tr("Username saved")); }}>
			<div class="grow">
				<label for="ap-user" class="font-semibold">{tr("Username")}</label>
				<input id="ap-user" class="input w-full" class:input-error={errors.username} maxlength="40" bind:value={username} required autocomplete="username" autocapitalize="none" spellcheck="false" aria-describedby="ap-user-h" />
			</div>
			<button class="btn" disabled={busy || username.trim().toLowerCase() === persona.v.username}>{tr("Save username")}</button>
			<p id="ap-user-h" class="m-0 small w-full {errors.username ? 'text-error' : 'muted'}">{errors.username || (auth.user.directory ? tr("Nobody else has it. Your teachers can find you by it.") : tr("Nobody else has it. You can log in with it instead of your email, and your teachers can find you by it."))}</p>
		</form>
		<form class="flex flex-wrap items-end gap-2" onsubmit={(e) => { e.preventDefault(); save({ alias }, alias.trim() ? tr("Alias saved") : tr("Alias removed")); }}>
			<div class="grow">
				<label for="ap-alias" class="font-semibold">{tr("Alias")} <span class="muted font-normal">{tr("(optional)")}</span></label>
				<input id="ap-alias" class="input w-full" class:input-error={errors.alias} maxlength="30" bind:value={alias} autocomplete="nickname" placeholder={tr("e.g. Quiz Whiz")} aria-describedby="ap-alias-h" />
			</div>
			<button class="btn" disabled={busy || alias.trim() === persona.v.alias}>{tr("Save alias")}</button>
			<p id="ap-alias-h" class="m-0 small w-full {errors.alias ? 'text-error' : 'muted'}">{errors.alias || tr("Shown instead of your name on quiz and poll leaderboards that don't show names. Your teacher still sees who you are.")}</p>
		</form>
		<fieldset class="m-0 border-0 p-0 vstack gap-2" aria-describedby="ap-fig-h">
			<legend class="font-semibold mb-1 px-0">{tr("Avatar")}</legend>
			<div class="flex flex-wrap gap-1.5" role="radiogroup" aria-label={tr("Avatar")}>
				<button type="button" role="radio" aria-checked={!persona.v.figure} class="fig" class:on={!persona.v.figure} disabled={busy} onclick={() => save({ figure: '' }, tr("Avatar removed"))} title={tr("No avatar")} aria-label={tr("No avatar")}><Avatar id="" name={auth.user.name} size={32} /></button>
				{#each persona.v.figures as f (f)}
					<button type="button" role="radio" aria-checked={persona.v.figure === f} class="fig" class:on={persona.v.figure === f} disabled={busy} onclick={() => save({ figure: f }, tr("Avatar saved"))} aria-label={f}><span aria-hidden="true">{f}</span></button>
				{/each}
			</div>
			<p id="ap-fig-h" class="m-0 small muted">{tr("Shown on leaderboards, in live dashboards and in your groups. Your profile picture, if you have one, is shown to your teachers instead.")}</p>
		</fieldset>
	</section>
{/if}

<style>
	.fig { width: 2.75rem; height: 2.75rem; display: grid; place-items: center; font-size: 1.5rem; line-height: 1; border: 2px solid transparent; border-radius: 999px; background: var(--color-base-200); cursor: pointer; }
	.fig:hover { border-color: var(--color-base-300); }
	.fig.on { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 12%, var(--color-base-100)); }
	.fig:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
</style>
