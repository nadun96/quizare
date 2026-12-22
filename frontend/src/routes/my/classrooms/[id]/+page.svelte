<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A student's one classroom (D-138): what's on now, what's due, what's
	// coming and everything they've completed, with its files.
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import MyFiles from '$lib/drive/MyFiles.svelte';
	import MyGroups from '$lib/classroom/MyGroups.svelte';
	import ClassIcon from '$lib/classroom/ClassIcon.svelte';
	import MyClassPresentations from '$lib/classpres/MyClassPresentations.svelte';
	import ResultsByPart from '$lib/my/ResultsByPart.svelte';
	import { requireLogin } from '$lib/guard.svelte';
	import { action, dateLine, kindOf, markLine, statusOf, withTutoring, type ClassroomWork, type WorkItem } from '$lib/my/classroomWork';
	import { TutorClient, tutoringConfig } from '$lib/tutoring/client';
	import type { CalendarEntry, MyClassroomAttendance } from '$lib/tutoring/types';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import { countLine } from '$lib/tries';

	const ready = requireLogin();
	const id = $derived(page.params.id ?? '');
	let work = $state<ClassroomWork | null>(null);
	let error = $state('');
	let view = $state<'all' | 'todo' | 'done' | 'results'>('all');

	async function load() {
		error = '';
		try {
			const w = await api.get<ClassroomWork>(`/api/my/classrooms/${id}/work`);
			work = w;
			if (w.status === 'active') addTutoring(w);
		} catch (e) {
			error = e instanceof ApiError && e.status === 404 ? tr("You aren’t enrolled in this classroom.") : tr("This classroom didn’t load. Try again.");
		}
	}
	// Tutoring is a separate service: the page shows without it.
	async function addTutoring(w: ClassroomWork) {
		try {
			if (!(await tutoringConfig()).enabled) return;
			const client = new TutorClient();
			const now = Date.now();
			const from = new Date(now - 864e5).toISOString();
			const to = new Date(now + 60 * 864e5).toISOString();
			const [cal, att] = await Promise.all([
				client.get<{ sessions: CalendarEntry[] }>(`/api/calendar?from=${from}&to=${to}`),
				client.get<{ classrooms: MyClassroomAttendance[] }>('/api/my/attendance')
			]);
			work = withTutoring(w, cal.sessions ?? [], att.classrooms ?? [], now);
		} catch {
			/* without tutoring sessions */
		}
	}
	$effect(() => {
		if (ready() && id) load();
	});
	// A quiz that ended without them can't be done any more, so it isn't to do.
	const missed = $derived((work?.due ?? []).filter((x) => x.status === 'missed'));
	const todo = $derived((work?.due ?? []).filter((x) => x.status !== 'missed'));
	const todoCount = $derived((work?.live.length ?? 0) + todo.length);
	const showTodo = $derived(view === 'all' || view === 'todo');
	const showDone = $derived(view === 'all' || view === 'done');
</script>

{#snippet row(it: WorkItem)}
	{@const k = kindOf(it.kind)}
	{@const s = statusOf(it.status)}
	{@const act = it.href ? action(it) : ''}
	<li class="item">
		<span class="kind" title={tr(k.label)}><Icon name={k.icon} size={17} /></span>
		<div class="grow min-w-0">
			<p class="m-0 font-semibold truncate">{it.title}</p>
			<p class="m-0 small muted">{tr(k.label)}{#if dateLine(it)}{' · '}{dateLine(it)}{/if}{#if it.detail && it.status !== 'live' && it.status !== 'missed'}{' · '}{it.detail}{/if}</p>
		</div>
		<span class="badge badge-soft badge-sm whitespace-nowrap {s.tone}">{tr(s.label)}</span>
		{#if act}<a class="btn btn-sm" class:btn-primary={it.status === 'live' || it.status === 'overdue' || it.status === 'due_soon'} href={it.href}>{act}</a>{/if}
	</li>
{/snippet}

<svelte:head><title>{tr("{0} · Classroom Quiz", [work?.name ?? tr("Classroom")])}</title></svelte:head>

<div class="page-container vstack">
	<p class="small m-0"><a href="/my">{tr("← My quizzes")}</a></p>
	{#if error}
		<div class="card card-border bg-base-100"><EmptyState icon="book" title={error}><a href="/my">{tr("Back to your classrooms")}</a></EmptyState></div>
	{:else if !work}
		<Skeleton lines={6} />
	{:else}
		<div>
			<h1 class="m-0 flex items-center gap-3"><ClassIcon id={work.classroom_id} icon={work.icon} size={40} />{work.name}</h1>
			<p class="m-0 small muted">{#if work.teacher}{tr("Teacher: {0}", [work.teacher])}{/if}{#if work.student_number}{tr(" · Your student ID:")} <strong class="tabular">{work.student_number}</strong>{/if}</p>
			{#if work.description}<p class="m-0 mt-1">{work.description}</p>{/if}
		</div>

		{#if work.status !== 'active'}
			<div class="alert alert-soft alert-warning" role="status"><Icon name="clock" size={18} />{tr("Your teacher hasn’t approved your enrolment yet. Your work appears here once they do.")}</div>
		{:else}
			<MyGroups classroomId={work.classroom_id} />
			<MyClassPresentations classroomId={work.classroom_id} />
			<div class="join self-start" role="group" aria-label={tr("Show")}>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'all'} aria-pressed={view === 'all'} onclick={() => (view = 'all')}>{tr("All")}</button>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'todo'} aria-pressed={view === 'todo'} onclick={() => (view = 'todo')}>{tr("To do ({0})", [todoCount])}</button>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'done'} aria-pressed={view === 'done'} onclick={() => (view = 'done')}>{tr("Completed ({0})", [work.completed.length])}</button>
				<button class="btn btn-sm join-item" class:btn-primary={view === 'results'} aria-pressed={view === 'results'} onclick={() => (view = 'results')}>{tr("Results")}</button>
			</div>

			{#if view === 'results'}
				<section aria-labelledby="results-h" class="card card-border bg-base-100 p-4 vstack gap-3">
					<h2 id="results-h" class="m-0 text-base">{tr("Your results")}</h2>
					<ResultsByPart completed={work.completed} course={work.name} />
				</section>
			{/if}

			{#if showTodo}
				{#if work.live.length}
					<section aria-labelledby="live-h" class="vstack gap-2">
						<h2 id="live-h" class="m-0 text-base">{tr("On now")}</h2>
						<ul class="list card card-border bg-base-100">{#each work.live as it (it.kind + it.id)}{@render row(it)}{/each}</ul>
					</section>
				{/if}
				<section aria-labelledby="due-h" class="vstack gap-2">
					<h2 id="due-h" class="m-0 text-base">{tr("To do")}</h2>
					{#if todo.length}
						<ul class="list card card-border bg-base-100">{#each todo as it (it.kind + it.id)}{@render row(it)}{/each}</ul>
					{:else}
						<p class="m-0 small muted">{tr("Nothing due. You’re up to date.")}</p>
					{/if}
				</section>
				{#if work.upcoming.length}
					<section aria-labelledby="up-h" class="vstack gap-2">
						<h2 id="up-h" class="m-0 text-base">{tr("Coming up")}</h2>
						<ul class="list card card-border bg-base-100">{#each work.upcoming as it (it.kind + it.id)}{@render row(it)}{/each}</ul>
					</section>
				{/if}
			{/if}

			{#if showDone && missed.length}
				<section aria-labelledby="missed-h" class="vstack gap-2">
					<h2 id="missed-h" class="m-0 text-base">{tr("Missed")}</h2>
					<p class="m-0 small muted">{tr("Quizzes that ended without you, in the last 60 days. Ask your teacher if you were away.")}</p>
					<ul class="list card card-border bg-base-100">{#each missed as it (it.kind + it.id)}{@render row(it)}{/each}</ul>
				</section>
			{/if}

			{#if showDone}
				<section aria-labelledby="done-h" class="vstack gap-2">
					<h2 id="done-h" class="m-0 text-base">{tr("Completed")}</h2>
					{#if work.completed.length}
						<ul class="list card card-border bg-base-100">
							{#each work.completed as d (d.kind + d.id)}
								{@const k = kindOf(d.kind)}
								{@const s = statusOf(d.status)}
								<li class="item">
									<span class="kind" title={tr(k.label)}><Icon name={k.icon} size={17} /></span>
									<div class="grow min-w-0">
										<p class="m-0 font-semibold truncate">{d.title}</p>
										<p class="m-0 small muted">{tr(k.label)}{#if d.at}{' · '}{dateLine(d)}{/if}{countLine(d.tries_count, d.tries ?? 0)}</p>
									</div>
									{#if markLine(d)}<span class="small tabular whitespace-nowrap" class:font-semibold={d.score != null}>{markLine(d)}</span>{/if}
									{#if d.passed != null}<span class="badge badge-soft badge-sm {d.passed ? 'badge-success' : 'badge-warning'}">{d.passed ? tr("Passed") : tr("Not passed")}</span>{:else}<span class="badge badge-soft badge-sm whitespace-nowrap {s.tone}">{tr(s.label)}</span>{/if}
									{#if d.href}<a class="btn btn-sm btn-ghost" href={d.href}>{d.kind === 'quiz' ? tr("Results") : tr("View")}</a>{/if}
								</li>
							{/each}
						</ul>
					{:else}
						<p class="m-0 small muted">{tr("Nothing completed yet.")}</p>
					{/if}
				</section>
			{/if}

			{#if view === 'all'}<MyFiles classroomId={work.classroom_id} />{/if}
		{/if}
	{/if}
</div>

<style>
	.list { list-style: none; margin: 0; padding: 0; overflow: hidden; }
	.item { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem; padding: 0.7rem 1rem; }
	.item + .item { border-top: 1px solid var(--color-base-200); }
	.item > .grow { flex: 1 1 12rem; }
	.kind { display: grid; place-items: center; flex: none; width: 2rem; height: 2rem; color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 10%, transparent); }
</style>
