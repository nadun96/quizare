<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The Live results tab of a quiz session (D-198): how many have answered
	// each question, how many are on it, and, if the teacher wants, the answers
	// so far, as in a poll.
	import { untrack } from 'svelte';
	import PollResults from '../poll/PollResults.svelte';
	import RichText from '../richtext/RichText.svelte';
	import EmptyState from '../ui/EmptyState.svelte';
	import Icon from '../ui/Icon.svelte';
	import Skeleton from '../ui/Skeleton.svelte';
	import { ProgressFeed } from './feed.svelte';
	import { overall, share } from './progress';

	let { sessionId }: { sessionId: string } = $props();
	const feed = new ProgressFeed();
	$effect(() => {
		const id = sessionId;
		return untrack(() => feed.follow(id));
	});
	const KEY = 'qp:live-results';
	function kept(): { results: boolean; answers: boolean } {
		try {
			const v = JSON.parse(localStorage.getItem(KEY) ?? '{}');
			return { results: v.results !== false, answers: v.answers === true };
		} catch {
			return { results: true, answers: false };
		}
	}
	let show = $state(kept());
	function remember() {
		try {
			localStorage.setItem(KEY, JSON.stringify(show));
		} catch { /* this page only */ }
	}
	// Results are open unless closed; new questions come in open.
	let closed = $state<string[]>([]);
	const v = $derived(feed.view);
	const all = $derived(v ? overall(v) : null);
	const allOpen = $derived(!!v?.questions.length && !v.questions.some((q) => closed.includes(q.question.id)));
	const toggle = (id: string) => (closed = closed.includes(id) ? closed.filter((x) => x !== id) : [...closed, id]);
</script>

<section class="vstack" aria-label={tr("Live results")}>
	<div class="card card-border bg-base-100 shadow-sm p-4 flex-row flex-wrap items-center gap-x-5 gap-y-3">
		<label class="flex items-center gap-2 font-normal"><input type="checkbox" class="toggle toggle-sm toggle-primary" bind:checked={show.results} onchange={remember} />{tr("Show results")}</label>
		<label class="flex items-center gap-2 font-normal" class:opacity-60={!show.results}><input type="checkbox" class="toggle toggle-sm toggle-primary" disabled={!show.results} bind:checked={show.answers} onchange={remember} />{tr("Show right answers")}</label>
		<span class="grow"></span>
		{#if feed.offline}<span class="badge badge-soft badge-warning gap-1"><Icon name="wifi-off" size={13} />{tr("reconnecting…")}</span>{/if}
		<a class="btn btn-sm" href="/t/sessions/{sessionId}/present" target="_blank" rel="noopener"><Icon name="monitor" size={16} />{tr("Show on the big screen")}</a>
	</div>
	<p class="small muted m-0">{tr("Only you see this page. Answers count as students give them, before they hand in, and can still change. Nobody is named here.")}</p>

	{#if feed.problem}<p class="alert alert-soft alert-warning">{feed.problem}</p>
	{:else if !v || !all}<Skeleton lines={5} />
	{:else if !v.questions.length}
		<div class="card card-border bg-base-100"><EmptyState icon="chart" title={tr("Nothing to show yet")}>{tr("Questions show here as soon as the first student has them.")}</EmptyState></div>
	{:else}
		<div class="flex flex-wrap items-center gap-3">
			<strong class="tabular">{tr("{0}% answered", [all.pct])}</strong>
			<progress class="progress progress-primary grow basis-40" value={all.pct} max="100" aria-label={tr("Answered so far")}></progress>
			<span class="small muted tabular">{tr("{0} of {1} finished", [all.finished, all.joined])}</span>
			{#if show.results}<button class="btn btn-sm btn-ghost" onclick={() => (closed = allOpen ? v.questions.map((q) => q.question.id) : [])}>{allOpen ? tr("Close all") : tr("Open all")}</button>{/if}
		</div>
		<ol class="qs">
			{#each v.questions as q, i (q.question.id)}
				{@const isOpen = show.results && !closed.includes(q.question.id)}
				<li class="card card-border bg-base-100 shadow-sm p-4 vstack gap-2">
					<div class="top">
						<strong class="tabular">Q{i + 1}</strong>
						<div class="min-w-0" class:clamp={!isOpen}><RichText text={q.question.text} format={q.question.body.format} blanks="chip" /></div>
						{#if show.results}<button class="btn btn-sm" aria-expanded={isOpen} aria-label={tr("Results of question {0}", [i + 1])} onclick={() => toggle(q.question.id)}>{isOpen ? tr("Close") : tr("Results")}</button>{/if}
					</div>
					<div class="flex flex-wrap items-center gap-3 small">
						<progress class="progress progress-primary w-40" value={share(q.answered, q.given)} max="100" aria-hidden="true"></progress>
						<span class="tabular">{tr("{0} of {1} answered", [q.answered, q.given])}</span>
						{#if q.here}<span class="badge badge-soft badge-info badge-sm tabular">{tr("{0} on it now", [q.here])}</span>{/if}
						{#if show.results && show.answers && q.right_pct !== null}<span class="badge badge-soft badge-success badge-sm tabular"><Icon name="check" size={12} />{tr("{0}% right", [q.right_pct])}</span>{/if}
					</div>
					{#if isOpen}<div class="pt-2"><PollResults question={q.question} result={q.result} answerKey={show.answers ? q.key : null} /></div>{/if}
				</li>
			{/each}
		</ol>
	{/if}
</section>

<style>
	.qs { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.6rem; }
	.top { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 0.75rem; align-items: start; }
	.clamp { max-height: 3em; overflow: hidden; }
</style>
