<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Assign a quiz as a self-paced questionnaire (D-205): students take it on
	// their own between two dates; it ends by itself when it closes.
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../api';
	import { fromLocalInput } from '../tutorial/tutorial';
	import type { Session } from '../types';
	import { defaultCloses, windowProblem } from './selfPaced';

	let { quizId, title: quizTitle, tries: quizTries, onclose }: { quizId: string; title: string; tries: number; onclose: () => void } = $props();

	let el = $state<HTMLDialogElement>();
	$effect(() => el?.showModal());
	// svelte-ignore state_referenced_locally
	let title = $state(quizTitle);
	let opens = $state('');
	let closes = $state(defaultCloses());
	// svelte-ignore state_referenced_locally
	let tries = $state(quizTries);
	let error = $state('');
	let busy = $state(false);

	async function assign(e: SubmitEvent) {
		e.preventDefault();
		error = windowProblem(opens, closes);
		if (error) return;
		busy = true;
		try {
			const n = Math.min(50, Math.max(0, Math.round(Number(tries) || 0)));
			const s = await api.post<Session>('/api/teacher/quizzes/' + quizId + '/sessions', { title, opens_at: fromLocalInput(opens) ?? null, closes_at: fromLocalInput(closes), settings: { tries: n } });
			goto('/t/sessions/' + s.id);
		} catch (err) {
			error = err instanceof ApiError ? err.message : tr("That didn’t work");
			busy = false;
		}
	}
</script>

<dialog bind:this={el} class="modal modal-bottom sm:modal-middle" aria-labelledby="assign-title" {onclose}>
	<form class="modal-box vstack" onsubmit={assign}>
		<div>
			<h2 id="assign-title" class="m-0 text-lg font-bold">{tr("Assign as questionnaire")}</h2>
			<p class="small muted m-0">{tr("Students take it on their own from their course page or To do, between the dates you choose. They start straight away, with the quiz’s own time limit, and it ends by itself when it closes.")}</p>
		</div>
		<div><label for="as-title">{tr("Title")}</label><input id="as-title" class="input w-full" maxlength="200" required bind:value={title} /></div>
		<div class="assign-dates">
			<div><label for="as-opens">{tr("Opens (empty: now)")}</label><input id="as-opens" class="input w-full" type="datetime-local" bind:value={opens} /></div>
			<div><label for="as-closes">{tr("Closes")}</label><input id="as-closes" class="input w-full" type="datetime-local" required bind:value={closes} min={opens || undefined} /></div>
		</div>
		<div><label for="as-tries">{tr("Tries per student")}</label><input id="as-tries" class="input w-32" type="number" min="0" max="50" bind:value={tries} /><span class="small muted">{' '}{tr("0 = no limit")}</span></div>
		<p class="small muted m-0">{tr("Leaving the page is only recorded, because students are on their own devices. You can change that in the session’s settings.")}</p>
		{#if error}<p class="alert alert-soft alert-error small m-0" role="alert">{error}</p>{/if}
		<div class="modal-action mt-0">
			<button type="button" class="btn" onclick={() => el?.close()}>{tr("Cancel")}</button>
			<button class="btn btn-primary" disabled={busy}>{tr("Assign")}</button>
		</div>
	</form>
</dialog>

<style>
	.assign-dates {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 0.75rem;
	}
	@media (max-width: 640px) {
		.assign-dates {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
