<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// How far the AI's feedback on one question is, for the teacher (D-182).
	import { api, ApiError } from '../api';
	import { toast } from '../ui/toast.svelte';
	import type { FeedbackCount } from './feedback';

	let { pollId, questionId, count, hasKey, onchange }: { pollId: string; questionId: string; count: FeedbackCount; hasKey: boolean; onchange: () => void } = $props();
	const missing = $derived(count.none + count.failed);
	let busy = $state(false);

	async function ask(again: boolean) {
		busy = true;
		try {
			const r = await api.post<{ queued: number }>('/api/teacher/polls/' + pollId + '/feedback', { question_id: questionId, again });
			toast(tr("{0} answers are in the queue", [r.queued]));
			onchange();
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work"), 'error');
		} finally {
			busy = false;
		}
	}
</script>

<div class="row small mt-3" role="group" aria-label={tr("AI feedback")}>
	<span class="badge badge-soft badge-info badge-sm">{tr("AI feedback")}</span>
	{#if !hasKey}
		<span>{tr("No AI key yet, so nobody gets feedback.")} <a class="link" href="/t/settings">{tr("Add one in Settings")}</a></span>
	{:else}
		{#if count.waiting}<span><span class="loading loading-spinner loading-xs" aria-hidden="true"></span> {tr("{0} in the queue", [count.waiting])}</span>{/if}
		<span class="tabular">{tr("{0} done", [count.done])}</span>
		{#if count.failed}<span class="text-error">{tr("{0} failed: {1}", [count.failed, count.error ?? ''])}</span>{/if}
		{#if missing}<button class="btn btn-xs" disabled={busy} onclick={() => ask(false)}>{tr("Ask for {0} more", [missing])}</button>{/if}
		{#if count.done && !count.waiting}<button class="btn btn-ghost btn-xs" disabled={busy} title={tr("After changing what the AI is told")} onclick={() => ask(true)}>{tr("Write all again")}</button>{/if}
	{/if}
</div>
