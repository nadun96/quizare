<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Conduct a poll as an exam (D-181): choose where it belongs, its marks and
	// its rules. It becomes a quiz, so sign-in, marking and results work as there.
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../api';
	import TopicSelect from '../classroom/TopicSelect.svelte';
	import type { Classroom, Quiz, Session } from '../types';
	import { count } from '../words';
	import Icon from '../ui/Icon.svelte';
	import { examSettings, PRESETS, presetOf, type ExamRules } from './exam';
	import type { Poll } from './types';

	let { poll, classrooms, onclose, oncreated }: { poll: Poll; classrooms: Classroom[]; onclose: () => void; oncreated: () => void } = $props();
	type Note = { code: string; text: string; kind: 'any' | 'partial' | 'manual' };

	let el = $state<HTMLDialogElement>();
	$effect(() => el?.showModal());
	// svelte-ignore state_referenced_locally
	let title = $state(poll.title);
	// svelte-ignore state_referenced_locally
	let classroomId = $state(poll.classroom_id ?? '');
	// svelte-ignore state_referenced_locally
	let topicId = $state<string | null>(poll.topic_id);
	// svelte-ignore state_referenced_locally
	let marksBy = $state<'same' | 'points'>(poll.scoring ? 'points' : 'same');
	let marks = $state(1);
	let rules = $state<ExamRules>({ ...PRESETS.strict });
	const preset = $derived(presetOf(rules));
	let error = $state('');
	let busy = $state(false);
	let made = $state<{ quiz: Quiz; notes: Note[] } | null>(null);

	const KINDS = { strict: ['Strict', 'One way, leaving ends it, shuffled, you start it'], standard: ['Standard', 'Free order, two warnings'], relaxed: ['Relaxed', 'No limit, three tries'] } as const;
	const NOTE: Record<Note['kind'], string> = {
		any: 'No right answer is set, so any answer earns the marks.',
		partial: 'Only part of its right answer is set, so any answer earns the marks until you finish it.',
		manual: 'Marked by the AI if you have a key, or by you.'
	};

	async function create(e: SubmitEvent) {
		e.preventDefault();
		if (!topicId) {
			error = tr("Choose the course and topic the exam belongs to.");
			return;
		}
		busy = true;
		error = '';
		try {
			made = await api.post('/api/teacher/polls/' + poll.id + '/exams', { title, topic_id: topicId, marks: marksBy === 'same' ? Number(marks) || 1 : 0, settings: examSettings(rules) });
			oncreated();
		} catch (err) {
			error = err instanceof ApiError ? (Object.values(err.fields).join('; ') || err.message) : tr("That didn’t work");
		} finally {
			busy = false;
		}
	}
	async function start() {
		busy = true;
		try {
			const s = await api.post<Session>('/api/teacher/quizzes/' + made!.quiz.id + '/sessions', {});
			goto('/t/sessions/' + s.id);
		} catch (err) {
			error = err instanceof ApiError ? err.message : tr("That didn’t work");
			busy = false;
		}
	}
</script>

<dialog bind:this={el} class="modal modal-bottom sm:modal-middle" aria-labelledby="exam-title" {onclose}>
	{#if made}
		<div class="modal-box vstack">
			<h2 id="exam-title" class="m-0 text-lg font-bold flex items-center gap-2"><Icon name="check-circle" />{tr("“{0}” is ready", [made.quiz.title])}</h2>
			<p class="m-0">{tr("{0}, {1}. Students sign in and join with the session’s code.", [count(made.quiz.question_count, 'question'), count(made.quiz.total_marks, 'mark')])}</p>
			{#if made.notes.length}
				<div class="alert alert-soft alert-info block">
					<strong class="small">{tr("Worth a look before you start")}</strong>
					<ul class="m-0 mt-1 pl-4 small">{#each made.notes as n (n.code)}<li><strong>{n.code}</strong> {n.text}<br /><span class="muted">{tr(NOTE[n.kind])}</span></li>{/each}</ul>
				</div>
			{/if}
			{#if error}<p class="alert alert-soft alert-error small m-0">{error}</p>{/if}
			<div class="modal-action mt-0">
				<button class="btn" onclick={() => el?.close()}>{tr("Close")}</button>
				<a class="btn" href={'/t/quizzes/' + made.quiz.id}>{tr("Open and edit")}</a>
				<button class="btn btn-primary" disabled={busy} onclick={start}>{tr("Start a session")}</button>
			</div>
		</div>
	{:else}
		<form class="modal-box vstack max-w-2xl" onsubmit={create}>
			<div>
				<h2 id="exam-title" class="m-0 text-lg font-bold">{tr("Conduct as an exam")}</h2>
				<p class="small muted m-0">{tr("Students sign in and answer on their own, with a waiting room, time limits and rules. Answers are marked and go to the course’s results. The poll itself doesn’t change.")}</p>
			</div>
			<div><label for="ex-title">{tr("Title")}</label><input id="ex-title" class="input w-full" maxlength="200" required bind:value={title} /></div>
			<div class="row items-end">
				<div class="min-w-40 flex-1"><label for="ex-class">{tr("Course")}</label>
					<select id="ex-class" class="select w-full" bind:value={classroomId} required><option value="">{tr("Choose…")}</option>{#each classrooms as c (c.id)}<option value={c.id}>{c.name}</option>{/each}</select></div>
				{#if classroomId}<div class="min-w-40 flex-1"><span class="small font-semibold">{tr("Topic")}</span><TopicSelect {classroomId} bind:value={topicId} /></div>{/if}
			</div>
			<div class="row">
				<label class="row small m-0 font-normal"><input type="radio" class="radio radio-sm" bind:group={marksBy} value="same" />{tr("Each question")}</label>
				<label class="input input-sm w-28"><input type="number" min="0.25" step="0.25" bind:value={marks} disabled={marksBy !== 'same'} aria-label={tr("Marks for each question")} /><span class="muted">{tr("marks")}</span></label>
				<label class="row small m-0 font-normal"><input type="radio" class="radio radio-sm" bind:group={marksBy} value="points" />{tr("By the poll’s points (100 points = 1 mark)")}</label>
			</div>
			<fieldset class="vstack m-0 border-0 p-0" style="gap:0.6rem">
				<legend class="font-semibold">{tr("Rules")}</legend>
				<div class="presets">
					{#each Object.entries(KINDS) as [k, [name, hint]] (k)}
						<button type="button" class="preset" class:on={preset === k} aria-pressed={preset === k} onclick={() => (rules = { ...PRESETS[k as keyof typeof PRESETS] })}><strong>{tr(name)}</strong><span class="small muted">{tr(hint)}</span></button>
					{/each}
				</div>
				<div class="rules">
					<label>{tr("Time limit")}<span class="input input-sm w-full"><input type="number" min="0" max="1440" bind:value={rules.minutes} /><span class="muted">{tr("min, 0 = none")}</span></span></label>
					<label>{tr("Leaving the page")}<select class="select select-sm w-full" bind:value={rules.leaving}><option value="invalidate">{tr("Ends the exam")}</option><option value="warn_then_invalidate">{tr("Warns first, then ends it")}</option><option value="log_only">{tr("Is only recorded")}</option></select></label>
					{#if rules.leaving === 'warn_then_invalidate'}<label>{tr("Warnings")}<input class="input input-sm w-full" type="number" min="1" max="20" bind:value={rules.warnings} /></label>{/if}
					<label>{tr("Starts")}<select class="select select-sm w-full" bind:value={rules.start}><option value="teacher">{tr("When I start it, for everyone")}</option><option value="countdown">{tr("As each student is let in")}</option></select></label>
					<label>{tr("Results")}<select class="select select-sm w-full" bind:value={rules.release}><option value="manual">{tr("When I release them")}</option><option value="on_session_end">{tr("When the session ends")}</option><option value="immediate">{tr("Right after handing in")}</option></select></label>
					<label>{tr("Tries")}<span class="input input-sm w-full"><input type="number" min="0" max="50" bind:value={rules.tries} /><span class="muted">{tr("0 = no limit")}</span></span></label>
				</div>
				<div class="rules">
					<label class="check"><input type="checkbox" class="toggle toggle-sm" bind:checked={rules.one_way} />{tr("No going back to a question")}</label>
					<label class="check"><input type="checkbox" class="toggle toggle-sm" bind:checked={rules.shuffle_questions} />{tr("Shuffle the questions")}</label>
					<label class="check"><input type="checkbox" class="toggle toggle-sm" bind:checked={rules.shuffle_options} />{tr("Shuffle the choices")}</label>
					<label class="check"><input type="checkbox" class="toggle toggle-sm" bind:checked={rules.show_correct} />{tr("Show the right answers with results")}</label>
				</div>
				<p class="small muted m-0">{tr("Every quiz setting, such as teams, pools and AI marking, can be changed on the exam’s own page.")}</p>
			</fieldset>
			{#if error}<p class="alert alert-soft alert-error small m-0" role="alert">{error}</p>{/if}
			<div class="modal-action mt-0">
				<button type="button" class="btn" onclick={() => el?.close()}>{tr("Cancel")}</button>
				<button class="btn btn-primary" disabled={busy}>{#if busy}<span class="loading loading-spinner loading-sm"></span>{/if}{tr("Make the exam")}</button>
			</div>
		</form>
	{/if}
</dialog>

<style>
	.presets { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: 0.5rem; }
	.preset { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.1rem; text-align: left; padding: 0.6rem 0.75rem; border: 1.5px solid var(--color-base-300); border-radius: var(--radius-field); background: var(--color-base-100); cursor: pointer; }
	.preset.on { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 8%, var(--color-base-100)); }
	.rules { display: grid; grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr)); gap: 0.5rem 1rem; }
	.rules label { margin: 0; font-size: 0.85rem; }
	.rules .check { display: flex; align-items: center; gap: 0.5rem; font-weight: 400; }
</style>
