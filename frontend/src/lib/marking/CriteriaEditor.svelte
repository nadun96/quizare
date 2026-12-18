<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A rubric as separately marked criteria (D-180): the AI gives each its own
	// mark and reason, and together they make the question's marks.
	import type { Criterion } from '../types';
	import { promptDialog } from '../ui/dialog.svelte';
	import { toast } from '../ui/toast.svelte';
	import { parseCriteria, totalMarks } from './criteria';

	let { criteria = $bindable([]) }: { criteria?: Criterion[] } = $props();
	const total = $derived(totalMarks(criteria));

	async function paste() {
		const text = await promptDialog({ title: tr("Paste a rubric"), body: tr("One criterion per line: name | what earns the marks | marks. You can also copy the rows from a spreadsheet."), label: tr("Rubric"), multiline: true, maxlength: 20000, confirm: tr("Add") });
		if (!text) return;
		const r = parseCriteria(text);
		criteria = [...criteria.filter((c) => c.name.trim()), ...r.criteria].slice(0, 20);
		if (r.skipped.length) toast(tr("Skipped line {0}: it needs a name and marks.", [r.skipped.join(', ')]), 'warning');
	}
</script>

<fieldset class="vstack">
	<legend><strong>{tr("Rubric criteria")}</strong> {#if criteria.length}<span class="small muted">{tr("together {0} marks, the question’s marks", [total])}</span>{/if}</legend>
	<p class="small muted m-0">{tr("The AI marks each criterion on its own and says why. You can change any of them in Results.")}</p>
	{#each criteria as c, i (i)}
		<div class="crit">
			<input class="input w-full" bind:value={c.name} maxlength="120" placeholder={tr("e.g. Uses correct facts")} aria-label={tr("Criterion {0}", [i + 1])} />
			<label class="input w-28"><input type="number" min="0.25" step="0.25" bind:value={c.marks} aria-label={tr("Marks for criterion {0}", [i + 1])} /><span class="muted small">{tr("marks")}</span></label>
			<button type="button" class="btn btn-sm self-center" aria-label={tr("Remove criterion {0}", [i + 1])} onclick={() => criteria.splice(i, 1)}>✕</button>
			<textarea class="textarea w-full desc" rows="2" bind:value={c.description} maxlength="1000" placeholder={tr("What earns these marks, and what loses them")} aria-label={tr("Description of criterion {0}", [i + 1])}></textarea>
		</div>
	{/each}
	<div class="row">
		<button type="button" class="btn btn-sm" disabled={criteria.length >= 20} onclick={() => criteria.push({ id: '', name: '', description: '', marks: 1 })}>{tr("Add a criterion")}</button>
		<button type="button" class="btn btn-sm" disabled={criteria.length >= 20} onclick={paste}>{tr("Paste a rubric")}</button>
	</div>
</fieldset>

<style>
	.crit { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; gap: 0.4rem 0.5rem; padding-bottom: 0.5rem; border-bottom: 1px solid var(--color-base-300); }
	.desc { grid-column: 1 / -1; }
	@media (max-width: 30rem) { .crit { grid-template-columns: minmax(0, 1fr) auto; } .crit > :first-child { grid-column: 1 / -1; } }
</style>
