<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A quiz session or a poll as papers to print or save as PDF (D-183): blank,
	// with the right answers, or each person's answers with marks, feedback and
	// the files they handed in.
	import { page } from '$app/state';
	import { tick } from 'svelte';
	import { api } from '$lib/api';
	import type { ReportHeader } from '$lib/grading/reportPdf';
	import { requireRole } from '$lib/guard.svelte';
	import { fromPoll, fromSession, type Paper, type PaperPerson, type QuizQuestion, type RunLike, type SessionResult } from '$lib/paper/paper';
	import PaperQuestion from '$lib/paper/PaperQuestion.svelte';
	import type { Session } from '$lib/types';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';

	const ready = requireRole('teacher');
	const kind = $derived(page.params.kind ?? '');
	const id = $derived(page.params.id ?? '');
	let paper = $state<Paper | null>(null);
	let header = $state<ReportHeader | null>(null);
	let error = $state('');
	let mode = $state<'answered' | 'blank' | 'key'>('answered');
	let show = $state({ key: true, marks: true, feedback: true, files: true, names: true });
	let off = $state<Record<string, boolean>>({}); // people left out
	let find = $state('');
	let readFiles = $state<Record<string, boolean>>({});
	let printing = $state(false);
	let sheets = $state<HTMLElement>();

	async function load(): Promise<Paper> {
		if (kind === 'session') {
			const dash = await api.get<{ session: Session }>('/api/teacher/sessions/' + id);
			const results: SessionResult[] = [];
			for (let p = 1; ; p++) {
				const r = await api.get<{ results: SessionResult[]; total: number }>(`/api/teacher/sessions/${id}/results?review=0&size=100&page=${p}`);
				results.push(...(r.results ?? []));
				if (!r.results?.length || results.length >= r.total) break;
			}
			const quiz = (await api.get<{ questions: QuizQuestion[] }>('/api/teacher/quizzes/' + dash.session.quiz_id + '/questions')).questions ?? [];
			return fromSession(dash.session.title, dash.session.classroom_id ?? null, dash.session.created_at ?? null, results, quiz);
		}
		if (kind === 'poll') {
			const r = await api.get<RunLike & { opened_at: string | null }>(`/api/teacher/polls/${id}/paper`);
			return fromPoll(r, r.opened_at, `/api/teacher/polls/${id}/files`);
		}
		// Running a poll again clears its files, so an earlier session has only their names.
		const r = await api.get<RunLike & { poll_id: string; started_at: string }>('/api/teacher/poll-runs/' + id);
		return fromPoll(r, r.started_at, `/api/teacher/polls/${r.poll_id}/files`);
	}
	$effect(() => {
		if (!ready() || !id) return;
		load()
			.then(async (p) => {
				if (p.classroomId) header = await api.get<ReportHeader>(`/api/teacher/classrooms/${p.classroomId}/report-header`).catch(() => null);
				if (!p.people.length) mode = 'blank';
				paper = p;
			})
			.catch((e) => (error = e.message || tr("That didn’t load")));
	});

	const nameOf = (p: PaperPerson, i: number) => (show.names && p.name ? p.name : kind === 'session' ? tr("Student {0}", [i + 1]) : tr("Participant {0}", [i + 1]));
	const everyone = $derived((paper?.people ?? []).map((p, i) => ({ p, i })));
	const chosen = $derived(everyone.filter(({ p }) => !off[p.id]));
	const listed = $derived(everyone.filter(({ p }) => (p.name + ' ' + p.number).toLowerCase().includes(find.trim().toLowerCase())));
	const questionsOf = (p: PaperPerson) => paper!.questions.filter((q) => kind !== 'session' || q.id in p.answers);
	const shownFiles = $derived(mode === 'answered' && show.files ? chosen.flatMap(({ p }) => questionsOf(p).flatMap((q) => p.answers[q.id]?.response?.input?.file?.id ?? [])) : []);
	const filesLeft = $derived(shownFiles.filter((f) => !readFiles[f]).length);
	const date = $derived(paper?.date ? new Date(paper.date).toLocaleDateString(localeTag(), { day: 'numeric', month: 'long', year: 'numeric' }) : '');
	const total = $derived(paper?.questions.reduce((s, q) => s + (q.max ?? 0), 0) ?? 0);

	async function print() {
		printing = true;
		await tick();
		// Pictures further down load only when scrolled to: ask for all of them first.
		await Promise.all([...(sheets?.querySelectorAll('img') ?? [])].map((img) => {
			img.loading = 'eager';
			return img.complete ? null : new Promise((done) => {
				img.onload = img.onerror = done;
				setTimeout(done, 10_000);
			});
		}));
		printing = false;
		await tick();
		window.print();
	}
	const all = (v: boolean) => (off = v ? {} : Object.fromEntries(everyone.map(({ p }) => [p.id, true])));
</script>

<svelte:head><title>{paper?.title ?? tr("Print papers")}</title></svelte:head>

{#snippet top(p: PaperPerson | null, i: number)}
	<header class="top">
		{#if header?.logo}<img class="logo" src={header.logo} alt="" />{/if}
		<div class="grow">
			{#if header?.institution}<div class="inst">{header.institution}</div>{/if}
			<h1>{paper!.title}</h1>
			<div class="meta">{[header?.classroom, date, mode === 'key' ? tr("Right answers") : ''].filter(Boolean).join(' · ')}</div>
		</div>
		{#if p && show.marks && paper!.marked}<div class="score"><strong>{p.score} / {p.max}</strong>{#if p.pct != null}<span>{p.pct}%</span>{/if}</div>
		{:else if !p && total > 0}<div class="score"><span>{tr("Out of")}</span><strong>{total}</strong></div>{/if}
	</header>
	{#if p}<p class="who"><strong>{nameOf(p, i)}</strong>{#if show.names && p.number}{' · '}{p.number}{/if}{#if p.note}{' '}<span class="flag">{p.note === 'invalidated' ? tr("(attempt invalidated)") : tr("(still being marked)")}</span>{/if}</p>
	{:else if mode === 'blank'}<p class="who blank-who"><span>{tr("Name")}</span><i></i><span>{tr("Student ID")}</span><i></i></p>{/if}
{/snippet}

<div class="screen">
	<div class="bar">
		<strong class="grow truncate">{tr("Print papers")}</strong>
		{#if filesLeft}<span class="small muted" role="status"><span class="loading loading-spinner loading-xs"></span> {tr("Reading {0} files…", [filesLeft])}</span>{/if}
		<button class="btn btn-primary" disabled={!paper || !!filesLeft || printing || (mode === 'answered' && !chosen.length)} onclick={print}><Icon name="download" size={16} />{tr("Print or save as PDF")}</button>
	</div>
	{#if error}<p class="alert alert-soft alert-error m-4">{error}</p>
	{:else if !paper}<div class="p-6"><Skeleton lines={6} /></div>
	{:else}
		<div class="work">
			<aside class="side vstack" aria-label={tr("What to print")}>
				<fieldset class="vstack m-0 border-0 p-0" style="gap:0.4rem">
					<legend class="font-semibold">{tr("Print")}</legend>
					<label class="opt"><input type="radio" class="radio radio-sm" bind:group={mode} value="answered" disabled={!paper.people.length} />{tr("Answered papers")}</label>
					<label class="opt"><input type="radio" class="radio radio-sm" bind:group={mode} value="blank" />{tr("A blank paper")}</label>
					<label class="opt"><input type="radio" class="radio radio-sm" bind:group={mode} value="key" />{tr("The right answers")}</label>
				</fieldset>
				{#if mode === 'answered'}
					<fieldset class="vstack m-0 border-0 p-0" style="gap:0.4rem">
						<legend class="font-semibold">{tr("Show")}</legend>
						<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={show.names} />{tr("Names")}</label>
						{#if paper.marked}<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={show.marks} />{tr("Marks")}</label>{/if}
						<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={show.key} />{tr("Right answers")}</label>
						<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={show.feedback} />{tr("Feedback")}</label>
						<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={show.files} />{tr("Uploaded files")}</label>
					</fieldset>
					<fieldset class="vstack m-0 border-0 p-0" style="gap:0.4rem">
						<legend class="font-semibold">{tr("People ({0} of {1})", [chosen.length, everyone.length])}</legend>
						<div class="flex gap-2"><button type="button" class="btn btn-xs" onclick={() => all(true)}>{tr("All")}</button><button type="button" class="btn btn-xs" onclick={() => all(false)}>{tr("None")}</button></div>
						{#if everyone.length > 8}<input class="input input-sm w-full" type="search" bind:value={find} placeholder={tr("Name or student ID")} aria-label={tr("Find a person")} />{/if}
						<div class="people">
							{#each listed as { p, i } (p.id)}<label class="opt"><input type="checkbox" class="checkbox checkbox-sm" checked={!off[p.id]} onchange={(e) => (off[p.id] = !e.currentTarget.checked)} /><span class="truncate">{nameOf(p, i)}</span></label>{/each}
						</div>
					</fieldset>
				{/if}
			</aside>
			<div class="sheets" data-theme="quiz" bind:this={sheets}>
					{#if mode === 'answered'}
						{#each chosen as { p, i } (p.id)}
							<article class="sheet">
								{@render top(p, i)}
								{#each questionsOf(p) as q, k (q.id)}
									<PaperQuestion {q} n={k + 1} mode="answered" answer={p.answers[q.id]} files={p.files} showKey={show.key} showMarks={show.marks && paper.marked} showFeedback={show.feedback} showFiles={show.files} onfile={(f, ok) => (readFiles[f] = ok)} />
								{/each}
							</article>
						{:else}<p class="p-6 muted">{tr("Choose who to print.")}</p>{/each}
					{:else}
						<article class="sheet">
							{@render top(null, 0)}
							{#each paper.questions as q, k (q.id)}<PaperQuestion {q} n={k + 1} {mode} showKey={mode === 'key'} showMarks={paper.marked} showFeedback={false} showFiles={false} />{:else}<p>{tr("No questions.")}</p>{/each}
						</article>
					{/if}
			</div>
		</div>
	{/if}
</div>

<style>
	.bar { position: sticky; top: 0; z-index: 5; display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 1rem; background: var(--color-base-100); border-bottom: 1px solid var(--color-base-300); }
	.work { display: grid; gap: 1rem; padding: 1rem; grid-template-columns: 15rem minmax(0, 1fr); align-items: start; }
	.side { position: sticky; top: 4.5rem; max-height: calc(100dvh - 6rem); overflow: auto; padding: 1rem; background: var(--color-base-100); border: 1px solid var(--color-base-300); }
	.opt { display: flex; align-items: center; gap: 0.5rem; margin: 0; font-weight: 400; font-size: 0.9rem; min-width: 0; }
	.people { display: grid; gap: 0.35rem; max-height: 18rem; overflow: auto; }
	@media (max-width: 760px) { .work { grid-template-columns: minmax(0, 1fr); } .side { position: static; max-height: none; } }
	.sheets { background: none; display: grid; gap: 1rem; justify-items: center; min-width: 0; }
	.sheet { width: 100%; max-width: 21cm; min-height: 12cm; padding: 1.4cm; background: #fff; color: #111; border: 1px solid var(--color-base-300); font-size: 11pt; line-height: 1.45; }
	.top { display: flex; gap: 0.9rem; align-items: center; margin-bottom: 0.7rem; padding-bottom: 0.5rem; border-bottom: 2px solid #333; }
	.logo { max-height: 1.6cm; max-width: 4cm; }
	.top h1 { margin: 0; font-size: 15pt; color: #111; }
	.inst { font-weight: 600; color: #444; }
	.meta { color: #555; font-size: 9.5pt; }
	.score { display: grid; justify-items: end; font-size: 13pt; white-space: nowrap; }
	.score span { font-size: 9.5pt; color: #555; }
	.who { margin: 0 0 1rem; }
	.flag { color: #a33; }
	.blank-who { display: grid; grid-template-columns: auto 1fr auto 0.6fr; gap: 0.5rem; align-items: end; }
	.blank-who i { border-bottom: 1px solid #333; }
	@page { size: A4; margin: 14mm; }
	@media print {
		.bar, .side { display: none; }
		.work, .sheets { display: block; padding: 0; }
		.sheet { max-width: none; min-height: 0; padding: 0; border: 0; }
		.sheet + .sheet { break-before: page; }
		:global(html), :global(body) { background: #fff !important; }
		.sheet { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
	}
</style>
