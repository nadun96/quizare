<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A teacher's mark for one answer: a score, or a mark per rubric criterion
	// (D-180) that adds up to it, with feedback for the student.
	import { api, ApiError } from '../api';
	import type { CriterionMark, Key } from '../types';

	type M = { question_id: string; code: string; score: number | null; max_score: number; key: Key; criteria?: CriterionMark[]; feedback: string; ai_feedback: string };
	let { attemptId, mark, who, onsaved, onclose }: { attemptId: string; mark: M; who: string; onsaved: () => void; onclose: () => void } = $props();

	let el = $state<HTMLDialogElement>();
	$effect(() => el?.showModal());
	// The parent opens a new dialog for each answer.
	// svelte-ignore state_referenced_locally
	const m = mark;
	const list = m.key?.criteria ?? [];
	let parts = $state<(number | null)[]>(list.map((c) => m.criteria?.find((x) => x.id === c.id)?.score ?? null));
	let score = $state<number | null>(m.score);
	let feedback = $state(m.feedback || m.ai_feedback || '');
	let error = $state('');
	let saving = $state(false);
	// Marks typed for the criteria decide the score; until then it's free.
	let byParts = $state(list.length > 0 && !!m.criteria?.length);
	const sum = $derived(Math.round(parts.reduce<number>((n, p) => n + (Number(p) || 0), 0) * 100) / 100);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		error = '';
		const body: Record<string, unknown> = { feedback };
		if (byParts) body.criteria = Object.fromEntries(list.map((c, i) => [c.id, Number(parts[i]) || 0]));
		else if (score !== null && String(score) !== '') body.score = Number(score);
		try {
			await api.put('/api/teacher/marks/' + attemptId + '/' + m.question_id, body);
			onsaved();
			el?.close();
		} catch (err) {
			error = err instanceof ApiError ? (Object.values(err.fields).join('; ') || err.message) : tr("Save failed");
		} finally {
			saving = false;
		}
	}
</script>

<dialog bind:this={el} class="modal modal-bottom sm:modal-middle" aria-labelledby="mark-title" {onclose}>
	<form class="modal-box vstack" onsubmit={save}>
		<h2 id="mark-title" class="m-0 text-lg font-bold">{tr("Mark for {0}", [m.code])} <span class="small muted font-normal">{who}</span></h2>
		{#if list.length}
			<div class="vstack" style="gap:0.5rem">
				{#each list as c, i (c.id)}
					<div class="flex items-start gap-3">
						<span class="min-w-0 flex-1"><strong class="small">{c.name}</strong>{#if c.description}<br /><span class="small muted">{c.description}</span>{/if}</span>
						<label class="input input-sm w-28 flex-none"><input type="number" min="0" max={c.marks} step="0.01" bind:value={parts[i]} oninput={() => (byParts = true)} aria-label={tr("Marks for {0}", [c.name])} /><span class="muted">/ {c.marks}</span></label>
					</div>
				{/each}
			</div>
		{/if}
		<div>
			<label for="mark-score">{tr("Score")}</label>
			{#if byParts}
				<p class="m-0"><strong class="tabular">{sum} / {m.max_score}</strong> <button type="button" class="link small" onclick={() => { byParts = false; score = sum; }}>{tr("Type one score instead")}</button></p>
			{:else}
				<label class="input w-36"><input id="mark-score" type="number" max={m.max_score} step="0.01" inputmode="decimal" bind:value={score} /><span class="muted">/ {m.max_score}</span></label>
				<p class="small muted m-0">{tr("Leave it empty to keep the current mark.")}</p>
			{/if}
		</div>
		<div><label for="mark-fb">{tr("Feedback for the student")}</label><textarea id="mark-fb" class="textarea w-full" rows="4" maxlength="2000" bind:value={feedback} placeholder={tr("Optional. Shown with the mark when results are released.")}></textarea></div>
		{#if error}<p class="alert alert-soft alert-error small m-0">{error}</p>{/if}
		<div class="modal-action mt-0">
			<button type="button" class="btn" onclick={() => el?.close()}>{tr("Cancel")}</button>
			<button class="btn btn-primary" disabled={saving}>{tr("Save mark")}</button>
		</div>
	</form>
</dialog>
