<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A participant's AI feedback on one answer, or where it is in the queue (D-182).
	import Icon from '../ui/Icon.svelte';
	import type { Feedback } from './feedback';

	let { feedback }: { feedback: Feedback } = $props();
</script>

<div class="note" class:done={feedback.status === 'done'} role="status">
	{#if feedback.status === 'pending'}
		<span class="loading loading-dots loading-sm" aria-hidden="true"></span>
		<span>{tr("The AI is reading your answer…")}{#if feedback.ahead}<span class="muted"> {tr("{0} ahead of you", [feedback.ahead])}</span>{/if}</span>
	{:else if feedback.status === 'held'}
		<Icon name="clock" size={18} /><span>{tr("Your feedback comes when the right answer is shown.")}</span>
	{:else if feedback.status === 'failed'}
		<Icon name="info" size={18} /><span class="muted">{tr("No AI feedback for this answer. It’s saved all the same.")}</span>
	{:else}
		<Icon name="star" size={18} />
		<span class="min-w-0"><strong>{tr("AI feedback")}</strong><span class="block whitespace-pre-wrap">{feedback.text}</span></span>
	{/if}
</div>

<style>
	.note { display: flex; gap: 0.6rem; align-items: flex-start; margin-top: 0.75rem; padding: 0.65rem 0.85rem; border-radius: var(--radius-box); background: var(--color-base-200); overflow-wrap: anywhere; }
	.note :global(svg), .loading { flex: none; margin-top: 0.1rem; }
	.done { background: color-mix(in oklab, var(--color-info) 12%, var(--color-base-100)); }
	.done :global(svg) { color: var(--color-info); }
</style>
