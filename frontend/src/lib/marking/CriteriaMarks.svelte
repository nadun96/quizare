<script lang="ts">
	// Marks per rubric criterion, with the AI's reason for each (D-180).
	import type { CriterionMark } from '../types';
	let { criteria }: { criteria: CriterionMark[] } = $props();
</script>

<ul class="crits">
	{#each criteria as c (c.id)}
		<li><span><strong>{c.name}</strong>{#if c.comment}<span class="muted"> — {c.comment}</span>{/if}</span><span class="tabular flex-none">{c.score} / {c.max}</span></li>
	{/each}
</ul>

<style>
	.crits { list-style: none; margin: 0.25rem 0; padding: 0; font-size: 0.85rem; max-width: 45rem; }
	li { display: flex; justify-content: space-between; gap: 1rem; padding: 0.2rem 0; border-bottom: 1px dashed var(--color-base-300); }
</style>
