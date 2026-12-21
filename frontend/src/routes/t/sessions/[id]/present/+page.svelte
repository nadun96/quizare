<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A quiz session on the big screen (D-198): progress only, until the
	// teacher shows the results, and then the right answers. It always opens
	// with both hidden. Keys: ← → question, R results, A answers, F full screen.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { requireRole } from '$lib/guard.svelte';
	import { ProgressFeed } from '$lib/live/feed.svelte';
	import { overall, share, stillAnswering } from '$lib/live/progress';
	import { lookAttrs, teacherLook } from '$lib/look.svelte';
	import PollResults from '$lib/poll/PollResults.svelte';
	import RichText from '$lib/richtext/RichText.svelte';
	import '@fontsource-variable/fredoka';
	import '$lib/poll/toon.css';
	import { confirmDialog } from '$lib/ui/dialog.svelte';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import IconBtn from '$lib/ui/IconBtn.svelte';
	import { flyIn } from '$lib/ui/motion';
	import Skeleton from '$lib/ui/Skeleton.svelte';

	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	const la = $derived(lookAttrs(teacherLook()));
	const feed = new ProgressFeed();
	$effect(() => {
		const sid = id;
		if (ready() && sid) return untrack(() => feed.follow(sid));
	});
	const v = $derived(feed.view);
	const all = $derived(v ? overall(v) : null);
	let at = $state(''); // the question shown; '' is all of them
	let results = $state(false);
	let answers = $state(false);
	const pos = $derived(Math.max(0, (v?.questions.findIndex((q) => q.question.id === at) ?? -1) + 1));
	const q = $derived(pos ? v?.questions[pos - 1] : undefined);
	const last = $derived(v?.questions.length ?? 0);

	function go(n: number) {
		if (v && n >= 0 && n <= last) at = n ? v.questions[n - 1].question.id : '';
	}
	/** Asked once while people are still answering: this is what the class sees. */
	let agreed = false;
	async function sure() {
		if (!v || agreed || !stillAnswering(v)) return true;
		agreed = await confirmDialog({ title: tr("Show results now?"), body: tr("Some students are still answering. What you show here can help them, or change their answers."), confirm: tr("Show") });
		return agreed;
	}
	async function setResults(on: boolean) {
		results = on && (await sure());
		if (!results) answers = false;
	}
	async function setAnswers(on: boolean) {
		answers = on && (await sure());
		if (answers) results = true;
	}
	const full = () => (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.().catch(() => {}));
	function key(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey || (e.target as HTMLElement)?.closest('input, textarea, select, dialog')) return;
		const k = e.key.toLowerCase();
		if (e.key === 'ArrowRight' || e.key === 'PageDown') (e.preventDefault(), go(pos + 1));
		else if (e.key === 'ArrowLeft' || e.key === 'PageUp') (e.preventDefault(), go(pos - 1));
		else if (k === 'r') setResults(!results);
		else if (k === 'a') setAnswers(!answers);
		else if (k === 'f') full();
	}
</script>

<svelte:window onkeydown={key} />
<svelte:head><title>{v ? tr("{0} · Live results", [v.title]) : tr("Live results")}</title></svelte:head>

<div class="stage toon" class:classic={!la.cartoon} data-theme={la.theme} style={la.style}>
	<header class="bar">
		<IconBtn icon="arrow-left" label={tr("Back")} hint={tr("Back to the session")} size={18} tip="right" href="/t/sessions/{id}?tab=live" />
		<strong class="truncate text-lg min-w-0">{v?.title ?? ''}</strong>
		<span class="grow"></span>
		{#if feed.offline}<span class="badge badge-soft badge-warning gap-1"><Icon name="wifi-off" size={14} />{tr("Reconnecting")}</span>
		{:else if v?.status === 'live'}<span class="badge badge-soft badge-lg gap-2"><span class="pulse" aria-hidden="true"></span>{tr("Live")}</span>
		{:else if v?.status === 'ended'}<span class="badge badge-soft badge-lg">{tr("Ended")}</span>{/if}
		<IconBtn icon="maximize" label={tr("Full screen")} hint={tr("Full screen (F)")} size={18} tip="left" onclick={full} />
	</header>

	<main class="main">
		{#if feed.problem}<p class="alert alert-soft alert-warning">{feed.problem}</p>
		{:else if !v || !all}<Skeleton lines={6} />
		{:else if !last}
			<div class="toon-panel p-6"><EmptyState icon="chart" title={tr("Nothing to show yet")}>{tr("Questions show here as soon as the first student has them.")}</EmptyState></div>
		{:else if q}
			{#key at}
				<section class="vstack gap-4" in:flyIn={{ x: 30, y: 0, duration: 260 }}>
					<div class="toon-panel p-5 vstack gap-3">
						<p class="m-0 muted text-lg">{tr("Question {0} of {1}", [pos, last])}</p>
						{#if results}<div class="qtext"><RichText text={q.question.text} format={q.question.body.format} blanks="line" /></div>{/if}
						<div class="flex flex-wrap items-center gap-4 text-xl">
							<strong class="tabular">{tr("{0} of {1} answered", [q.answered, q.given])}</strong>
							<progress class="progress progress-primary grow basis-60 h-4" value={share(q.answered, q.given)} max="100" aria-label={tr("Answered so far")}></progress>
							{#if q.here}<span class="muted tabular">{tr("{0} on it now", [q.here])}</span>{/if}
							{#if answers && q.right_pct !== null}<span class="badge badge-success badge-lg gap-1 tabular"><Icon name="check" size={16} />{tr("{0}% right", [q.right_pct])}</span>{/if}
						</div>
					</div>
					{#if results}<div class="toon-panel p-5"><PollResults question={q.question} result={q.result} big toon={la.cartoon} answerKey={answers ? q.key : null} /></div>{/if}
				</section>
			{/key}
		{:else}
			<div class="toon-panel p-6 text-center vstack gap-3">
				<p class="huge tabular m-0">{all.pct}%</p>
				<p class="m-0 text-xl">{tr("of all questions answered")}</p>
				<progress class="progress progress-primary h-4 w-full" value={all.pct} max="100" aria-label={tr("Answered so far")}></progress>
				<p class="m-0 text-xl tabular">{tr("{0} of {1} finished", [all.finished, all.joined])}</p>
			</div>
			<ol class="cells" aria-label={tr("Questions")}>
				{#each v.questions as x, i (x.question.id)}
					<li><button class="toon-panel cell" onclick={() => go(i + 1)} aria-label={tr("Question {0}: {1} of {2} answered", [i + 1, x.answered, x.given])}>
						<strong class="text-xl">{i + 1}</strong>
						<progress class="progress progress-primary w-full" value={share(x.answered, x.given)} max="100" aria-hidden="true"></progress>
						<span class="tabular">{x.answered}/{x.given}{#if answers && x.right_pct !== null}{' · '}{tr("{0}% right", [x.right_pct])}{/if}</span>
					</button></li>
				{/each}
			</ol>
		{/if}
	</main>

	{#if last}
		<footer class="controls">
			<button class="btn" disabled={pos === 0} onclick={() => go(pos - 1)}><Icon name="arrow-left" size={18} />{tr("Previous")}</button>
			{#if pos}<button class="btn" onclick={() => go(0)}>{tr("All questions")}</button>{/if}
			<button class="btn" aria-pressed={results} onclick={() => setResults(!results)}><Icon name={results ? 'eye-off' : 'eye'} size={18} />{results ? tr("Hide results") : tr("Show results")}</button>
			<button class="btn" aria-pressed={answers} onclick={() => setAnswers(!answers)}><Icon name="check-circle" size={18} />{answers ? tr("Hide right answers") : tr("Show right answers")}</button>
			<button class="btn btn-primary" disabled={pos >= last} onclick={() => go(pos + 1)}>{tr("Next")}<Icon name="arrow-right" size={18} /></button>
		</footer>
		<p class="keys small muted">{tr("← → question · R results · A right answers · F full screen")}</p>
	{/if}
</div>

<style>
	.stage { min-height: 100dvh; display: flex; flex-direction: column; overflow-x: clip; }
	.bar { display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 1.25rem; background: var(--color-base-100); border-bottom: var(--toon-line); }
	.main { flex: 1; width: 100%; max-width: 78rem; margin: 0 auto; padding: 1.5rem 1.25rem 1rem; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; align-content: start; }
	.qtext { font-size: clamp(1.25rem, 1rem + 1.2vw, 2rem); line-height: 1.3; font-weight: 600; overflow-wrap: anywhere; }
	.huge { font-size: clamp(3rem, 2rem + 6vw, 6rem); line-height: 1; font-weight: 700; }
	.cells { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.75rem; grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); }
	.cell { width: 100%; padding: 0.75rem; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.35rem; text-align: center; cursor: pointer; color: inherit; font: inherit; }
	.pulse { width: 0.65rem; height: 0.65rem; border-radius: 999px; background: var(--color-error); animation: beat 1.4s ease-in-out infinite; }
	@keyframes beat { 50% { opacity: 0.25; } }
	@media (prefers-reduced-motion: reduce) { .pulse { animation: none; } }
	.controls { display: flex; align-items: center; gap: 0.75rem; padding: 0.75rem 1.25rem; flex-wrap: wrap; justify-content: center; }
	.keys { text-align: center; margin: 0 0 0.75rem; }
	@media (max-width: 640px) { .keys { display: none; } }
</style>
