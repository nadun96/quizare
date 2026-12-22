<script lang="ts">
	import AnswerView from '$lib/marking/AnswerView.svelte';
	import CriteriaMarks from '$lib/marking/CriteriaMarks.svelte';
	import { tr } from '$lib/i18n/i18n.svelte';
	import MathText from '$lib/richtext/MathText.svelte';
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { describeKey } from '$lib/answerText';
	import { reviewNote, type Review } from '$lib/grading/review';
	import Icon from '$lib/ui/Icon.svelte';
	import type { CriterionMark, Key, Resource, Response, StudentQuestion } from '$lib/types';
	import RichText from '$lib/richtext/RichText.svelte';
	import Celebration from '$lib/progress/Celebration.svelte';
	import { news, progress, quizXP, type Badge } from '$lib/progress/progress.svelte';
	import GroupBadge from '$lib/classroom/GroupBadge.svelte';
	import { countText } from '$lib/tries';

	type Q = { question: StudentQuestion; response?: Response; correct_answer?: Key; score: number | null; max_score: number; status: string; correct: boolean | null; feedback?: string; ai_feedback?: string; ai_marked: boolean; criteria?: CriterionMark[]; feedback_resources?: Resource[] };
	type Team = { name: string; color: number; figure?: string; rank: number; of: number; pct: number; members: number; finished: number; complete: boolean };
	type Result = { review?: Review; session_title: string; score: number; max_score: number; pct: number; pass_mark_pct: number; passed: boolean; complete: boolean; state: string; questions: Q[]; team?: Team; try?: number; tries_count?: string };
	let res = $state<Result | null>(null);
	let error = $state('');
	let celebrate = $state<{ levelUp: boolean; badges: Badge[] } | null>(null);

	$effect(() => {
		api.get<Result>('/api/my/attempts/' + page.params.id + '/result')
			.then((r) => {
				res = r;
				// A released result may have brought a level or a badge (D-97).
				if (r.complete && r.state !== 'invalidated')
					progress.load(true).then(() => {
						if (progress.current) celebrate = news(progress.current);
					});
			})
			.catch((e) => (error = e instanceof ApiError ? e.message : tr("Could not load results")));
	});
</script>

<div class="page-container vstack" style="max-width:800px">
	{#if error}<p class="alert alert-soft alert-warning">{error}</p>{/if}
	{#if res}
		<h1>{res.session_title}</h1>
		<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row">
			<div><div class="muted small">{tr("Score")}</div><strong style="font-size:1.6rem">{res.score} / {res.max_score}</strong></div>
			<div><div class="muted small">{tr("Percent")}</div><strong style="font-size:1.6rem">{res.pct}%</strong></div>
			<span class="spacer"></span>
			{#if res.state === 'invalidated'}<span class="badge badge-soft badge-error">{tr("Attempt invalidated")}</span>
			{:else if !res.complete}<span class="badge badge-soft badge-warning">{tr("Marking in progress")}</span>
			{:else}<span class="badge badge-soft {res.passed ? 'ok' : 'danger'}">{tr("{0} (pass mark {1}%)", [res.passed ? tr("Passed") : tr("Not passed"), res.pass_mark_pct])}</span>
				<a class="xp-gain" href="/my" title={tr("XP: 10 for taking part, your percentage, and 20 for passing")}>{tr("+{0} XP", [quizXP(res.pct, res.passed)])}</a>{/if}
			{#if (res.try ?? 1) > 1 || res.tries_count === 'average' || res.tries_count === 'latest'}<p class="m-0 small muted w-full">{tr("Try {0}. {1}", [res.try ?? 1, countText(res.tries_count)])}</p>{/if}
		</div>
		{#if res.team}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row" aria-label={tr("Your team")}>
				<GroupBadge color={res.team.color} figure={res.team.figure} size={36} dot={18} />
				<div><div class="muted small">{tr("Your team")}</div><strong style="font-size:1.25rem">{res.team.name}</strong></div>
				<span class="spacer"></span>
				<div class="text-right"><div class="muted small">{tr("Team place")}</div><strong style="font-size:1.25rem">{tr("{0} of {1}", [res.team.rank, res.team.of])}</strong><div class="small muted">{res.team.pct}%{res.team.finished < res.team.members || !res.team.complete ? tr(" so far") : ''}</div></div>
			</div>
		{/if}
		{#if reviewNote(res.review)}<p class="alert alert-soft alert-info m-0" role="status"><Icon name="info" size={18} />{reviewNote(res.review)}</p>{/if}
		{#each res.questions as q, i (q.question.id)}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack">
				<div class="row">
					<strong>{tr("Question {0}", [i + 1])}</strong>
					<span class="spacer"></span>
					{#if q.ai_marked}<span class="tooltip" data-tip={tr("Marked by AI; your teacher can review it")}><span class="badge badge-soft">{tr("AI-marked")}</span></span>{/if}
					{#if q.score != null}
						<span class="badge badge-soft {q.correct ? 'ok' : q.score > 0 ? 'warn' : 'danger'}">{q.score} / {q.max_score}</span>
					{:else}<span class="badge badge-soft badge-warning">{tr("Being marked")}</span>{/if}
				</div>
				<RichText text={q.question.text} format={q.question.body.format} />
				{#if q.response !== undefined}<div><span class="muted small">{tr("Your answer")}</span><br /><AnswerView type={q.question.type} body={q.question.body} response={q.response} files={'/api/attempts/' + page.params.id + '/files'} /></div>{/if}
				{#if q.correct_answer && describeKey(q.question.type, q.question.body, q.correct_answer)}<p><span class="muted small">{q.question.type === 'ESSAY' ? tr("Model answer") : tr("Correct answer")}</span><br /><MathText text={describeKey(q.question.type, q.question.body, q.correct_answer)} /></p>{/if}
				{#if q.feedback}<div class="alert alert-soft alert-success"><RichText text={q.feedback} format={q.question.body.format} /></div>{/if}
				{#if q.criteria?.length}<CriteriaMarks criteria={q.criteria} />{/if}
				{#if q.ai_feedback}<p class="alert alert-soft alert-success" style="white-space:pre-wrap"><strong>{tr("Feedback:")}</strong> {q.ai_feedback}</p>{/if}
				{#each q.feedback_resources ?? [] as r (r.id)}<img src={r.url} alt={r.alt_text} style="max-width:100%" referrerpolicy="no-referrer" />{/each}
			</div>
		{/each}
	{/if}
</div>

<style>
	.xp-gain { display: inline-flex; align-items: center; padding: 0.2rem 0.65rem; border-radius: 9999px; font-weight: 700; font-size: 0.85rem; text-decoration: none;
		background: var(--color-accent); color: var(--color-accent-content); }
</style>

{#if celebrate && progress.current && (celebrate.levelUp || celebrate.badges.length)}
	<Celebration p={progress.current} levelUp={celebrate.levelUp} badges={celebrate.badges} onclose={() => (celebrate = null)} />
{/if}

