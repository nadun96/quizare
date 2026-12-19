<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A student's results in a course (D-185), lesson by lesson, by topic or by
	// module, from their finished work.
	import Icon from '../ui/Icon.svelte';
	import { saveFile } from '../tutoring/types';
	import { resultRows, resultsCSV, type DoneItem, type ResultsBy } from './classroomWork';

	let { completed, course = '' }: { completed: DoneItem[]; course?: string } = $props();
	let by = $state<ResultsBy>('topic');
	const rows = $derived(resultRows(completed, by));
	const csv = () => saveFile(`${['Results', course, by].filter(Boolean).join(' ').replace(/[\\/:*?"<>|]+/g, '-')}.csv`, resultsCSV(rows, by));
</script>

<div class="flex flex-wrap items-center gap-2">
	<div class="join" role="group" aria-label={tr("Results by")}>
		{#each [['lesson', tr("By lesson")], ['topic', tr("By topic")], ['module', tr("By module")]] as [v, l] (v)}
			<button class="btn btn-sm join-item" class:btn-primary={by === v} aria-pressed={by === v} onclick={() => (by = v as ResultsBy)}>{l}</button>
		{/each}
	</div>
	<span class="grow"></span>
	{#if rows.length}<button class="btn btn-sm btn-ghost" onclick={csv}><Icon name="download" size={15} />{tr("CSV")}</button>{/if}
</div>
{#if rows.length}
	<ul class="rows">
		{#each rows as r (r.key)}
			<li>
				<div class="head">
					<div class="min-w-0 name">
						<p class="m-0 font-semibold break-words">{#if r.href}<a href={r.href}>{r.name}</a>{:else}{r.key === 'none' ? tr("Other work") : r.name}{/if}</p>
						<p class="m-0 small muted">{#if r.under}{r.under}{/if}{#if by !== 'lesson'}{r.under ? ' · ' : ''}{tr("{0} done", [r.done])}{#if r.marked < r.done}{' · '}{tr("{0} waiting for marks", [r.done - r.marked])}{/if}{/if}</p>
					</div>
					<p class="m-0 tabular text-right">{#if r.pct != null}<strong>{r.pct}%</strong><br /><span class="small muted">{r.score} / {r.max}</span>{:else}<span class="small muted">{tr("No marks yet")}</span>{/if}</p>
				</div>
				{#if r.pct != null}<div class="track" aria-hidden="true"><div class="fill" style:width="{Math.max(0, Math.min(100, r.pct))}%"></div></div>{/if}
			</li>
		{/each}
	</ul>
{:else}
	<p class="m-0 small muted">{tr("Your results show here once you’ve finished a quiz, tutorial or assignment.")}</p>
{/if}

<style>
	.rows { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.9rem; }
	.head { display: flex; align-items: flex-start; justify-content: space-between; gap: 0.75rem; margin-bottom: 0.3rem; }
	.name { flex: 1 1 0; }
	.track { height: 8px; border-radius: 4px; background: var(--viz-accent-wash); overflow: hidden; }
	.fill { height: 100%; border-radius: 4px; background: var(--viz-accent); }
</style>
