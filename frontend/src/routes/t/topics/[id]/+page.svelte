<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	import { count } from '$lib/words';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import SettingsEditor from '$lib/SettingsEditor.svelte';
	import type { Overrides, Quiz, Topic } from '$lib/types';
	import { Paged } from '$lib/paged.svelte';
	import { urlState } from '$lib/urlstate';
	import ListSearch from '$lib/ui/ListSearch.svelte';
	import Pager from '$lib/ui/Pager.svelte';
	import ViewToggle from '$lib/ui/ViewToggle.svelte';
	import { views } from '$lib/ui/views.svelte';
	import SortHeader from '$lib/ui/SortHeader.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import GroupSetPicker from '$lib/classroom/GroupSetPicker.svelte';
	import TopicGroups from '$lib/classroom/TopicGroups.svelte';
	import ClassActivities from '$lib/classroom/ClassActivities.svelte';
	import type { Presentation } from '$lib/presentation/presentation';
	import type { Tutorial } from '$lib/tutorial/tutorial';
	import { fromLocalInput } from '$lib/tutorial/tutorial';
	import { progress, type Mode, type Offline } from '$lib/offline/offline';

	type Detail = Topic & { classroom_id: string; classroom_name: string; module_name: string };
	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	let topic = $state<Detail | null>(null);
	let status = $state(Paged.fromUrl(urlState, 'status'));
	// A topic's quizzes, one page at a time (PL-FR-02).
	const quizzes = new Paged<Quiz>(() => '/api/teacher/topics/' + id + '/quizzes', 'quizzes', { url: urlState, sort: 'created', filters: () => ({ status }) });
	let title = $state('');
	let errors = $state<Record<string, string>>({});

	// Interactive tutorials (D-74).
	let tutorials = $state<Tutorial[]>([]);
	let tutorialTitle = $state('');
	async function load() {
		topic = await api.get<Detail>('/api/teacher/topics/' + id);
		await quizzes.load();
		tutorials = (await api.get<{ tutorials: Tutorial[] }>('/api/teacher/topics/' + id + '/tutorials')).tutorials;
		presentations = (await api.get<{ presentations: Presentation[] }>('/api/teacher/topics/' + id + '/presentations')).presentations;
		offline = (await api.get<{ assignments: Offline[] }>('/api/teacher/topics/' + id + '/offline-assignments')).assignments;
	}
	// Offline assignments (D-159).
	let offline = $state<Offline[]>([]);
	let offlineTitle = $state('');
	let offlineMax = $state<number | null>(null);
	let offlineMode = $state<Mode>('individual');
	let offlineDue = $state('');
	let offlineSet = $state<string | null>(null);
	let offlineError = $state('');
	let groupsChanged = $state(0); // the topic's groups (D-192): offer the new ones
	async function createOffline(e: SubmitEvent) {
		e.preventDefault();
		offlineError = '';
		try {
			const o = await api.post<Offline>('/api/teacher/topics/' + id + '/offline-assignments', { title: offlineTitle, max_marks: Number(offlineMax), mode: offlineMode, group_set_id: offlineMode === 'group' ? offlineSet : null, due_at: fromLocalInput(offlineDue) ?? null });
			goto('/t/offline/' + o.id);
		} catch (err) {
			offlineError = err instanceof ApiError ? (Object.values(err.fields)[0] ?? err.message) : tr("That didn’t work. Try again.");
		}
	}
	// Presentations (D-76).
	let presentations = $state<Presentation[]>([]);
	let presentationTitle = $state('');
	async function createPresentation(e: SubmitEvent) {
		e.preventDefault();
		const p = await api.post<Presentation>('/api/teacher/topics/' + id + '/presentations', { title: presentationTitle });
		goto('/t/presentations/' + p.id);
	}
	async function createTutorial(e: SubmitEvent) {
		e.preventDefault();
		const t = await api.post<Tutorial>('/api/teacher/topics/' + id + '/tutorials', { title: tutorialTitle });
		goto('/t/tutorials/' + t.id);
	}
	$effect(() => {
		if (ready() && id) load();
	});
	async function create(e: SubmitEvent) {
		e.preventDefault();
		const q = await api.post<Quiz>('/api/teacher/topics/' + id + '/quizzes', { title });
		goto('/t/quizzes/' + q.id);
	}
	async function saveSettings(o: Overrides) {
		errors = {};
		try {
			await api.patch('/api/teacher/topics/' + id, { settings: o });
			await load();
		} catch (e) {
			if (e instanceof ApiError) errors = e.fields;
			throw e;
		}
	}
</script>

<div class="page-container vstack">
	{#if topic}
		<p class="small"><a href={'/t/classrooms/' + topic.classroom_id}>← {topic.classroom_name}</a> · {topic.module_name}</p>
		<h1>{topic.name}</h1>
		<div class="row">
			<ListSearch list={quizzes} placeholder={tr("Search quizzes")} label={tr("Search quizzes")} />
			<select class="select select-sm w-auto" bind:value={status} onchange={() => quizzes.refilter()} aria-label={tr("Status")}><option value="">{tr("All statuses")}</option><option value="draft">{tr("draft")}</option><option value="ready">{tr("ready")}</option><option value="archived">{tr("archived")}</option></select>
			<span class="spacer"></span><ViewToggle name="topic" />
		</div>
		<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
			<table class="table" class:as-cards={views.of('topic') === 'cards'}>
				<thead><tr><th><SortHeader list={quizzes} key="title" label={tr("Quiz")} /></th><th>{tr("Questions")}</th><th><SortHeader list={quizzes} key="status" label={tr("Status")} /></th><th><SortHeader list={quizzes} key="created" label={tr("Created")} /></th></tr></thead>
				<tbody>
					{#each quizzes.rows as q (q.id)}
						<tr>
							<td><a href={'/t/quizzes/' + q.id}>{q.title}</a></td>
							<td data-label={tr("Questions")}>{q.question_count} ({count(q.total_marks, 'mark')})</td>
							<td data-label={tr("Status")}><span class="badge badge-soft {q.status === 'ready' ? 'ok' : ''}">{q.status}</span></td>
							<td class="small tabular" data-label={tr("Created")}>{q.created_at ? new Date(q.created_at).toLocaleDateString(localeTag()) : ''}</td>
						</tr>
					{:else}<tr><td colspan="4" class="muted">{quizzes.q || status ? tr("No quizzes match.") : tr("No quizzes yet.")}</td></tr>{/each}
				</tbody>
			</table>
		</div>
		<Pager list={quizzes} label={tr("Quizzes")} />
		<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row" onsubmit={create}>
			<input class="input w-full" style="flex:1" bind:value={title} placeholder={tr("New quiz title")} required aria-label={tr("Quiz title")} />
			<button class="btn btn-primary">{tr("Create quiz")}</button>
		</form>
		<h2 class="mb-0 flex items-center gap-2"><Icon name="book" size={20} />{tr("Tutorials")}</h2>
		<p class="small muted m-0">{tr("Lessons in pages: reading, pictures and videos, with questions about them. Students work through them at their own pace.")}</p>
		{#if tutorials.length}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
				<table class="table" class:as-cards={views.of('topic') === 'cards'}>
					<thead><tr><th>{tr("Tutorial")}</th><th>{tr("Pages")}</th><th>{tr("Status")}</th><th>{tr("Due")}</th></tr></thead>
					<tbody>
						{#each tutorials as t (t.id)}
							<tr>
								<td><a href={'/t/tutorials/' + t.id}>{t.title}</a></td>
								<td class="tabular" data-label={tr("Pages")}>{t.page_count}</td>
								<td data-label={tr("Status")}><span class="badge badge-soft" class:ok={t.status === 'published'}>{t.status === 'published' ? tr("Published") : tr("Draft")}</span></td>
								<td class="small tabular" data-label={t.due_at ? tr("Due") : undefined}>{t.due_at ? new Date(t.due_at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }) : ''}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
		<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row" onsubmit={createTutorial}>
			<input class="input w-full" style="flex:1" bind:value={tutorialTitle} placeholder={tr("New tutorial title")} required maxlength="200" aria-label={tr("Tutorial title")} />
			<button class="btn btn-primary">{tr("Create tutorial")}</button>
		</form>
		<h2 class="mb-0 flex items-center gap-2"><Icon name="monitor" size={20} />{tr("Presentations")}</h2>
		<p class="small muted m-0">{tr("Slides from a PDF that students go through at their own pace. You see who saw which slides, and for how long.")}</p>
		{#if presentations.length}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
				<table class="table" class:as-cards={views.of('topic') === 'cards'}>
					<thead><tr><th>{tr("Presentation")}</th><th>{tr("Slides")}</th><th>{tr("Status")}</th></tr></thead>
					<tbody>
						{#each presentations as p (p.id)}
							<tr>
								<td><a href={'/t/presentations/' + p.id}>{p.title}</a></td>
								<td class="tabular" data-label={tr("Slides")}>{p.slide_count || '—'}</td>
								<td data-label={tr("Status")}><span class="badge badge-soft" class:ok={p.status === 'published'}>{p.status === 'published' ? tr("Published") : tr("Draft")}</span></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
		<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 row" onsubmit={createPresentation}>
			<input class="input w-full" style="flex:1" bind:value={presentationTitle} placeholder={tr("New presentation title")} required maxlength="200" aria-label={tr("Presentation title")} />
			<button class="btn btn-primary">{tr("Create presentation")}</button>
		</form>
		<h2 class="mb-0 flex items-center gap-2"><Icon name="pencil" size={20} />{tr("Offline assignments")}</h2>
		<p class="small muted m-0">{tr("Work done away from the platform: a project, a practical, a paper test. Enter the marks here, or download the class list, fill it in and upload it. A group assignment gives each group one mark.")}</p>
		{#if offline.length}
			<div class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 table-wrap">
				<table class="table" class:as-cards={views.of('topic') === 'cards'}>
					<thead><tr><th>{tr("Assignment")}</th><th>{tr("Marked")}</th><th>{tr("Out of")}</th><th>{tr("Due")}</th><th>{tr("Students see marks")}</th></tr></thead>
					<tbody>
						{#each offline as o (o.id)}
							<tr>
								<td><a href={'/t/offline/' + o.id}>{o.title}</a>{#if o.mode === 'group'} <span class="badge badge-ghost badge-sm">{tr("Groups")}</span>{/if}</td>
								<td class="small tabular" data-label={tr("Marked")}>{tr(progress(o))}</td>
								<td class="tabular" data-label={tr("Out of")}>{o.max_marks}</td>
								<td class="small tabular" data-label={o.due_at ? tr("Due") : undefined}>{o.due_at ? new Date(o.due_at).toLocaleString(localeTag(), { dateStyle: 'medium', timeStyle: 'short' }) : ''}</td>
								<td data-label={tr("Students see marks")}><span class="badge badge-soft" class:ok={!!o.released_at}>{o.released_at ? tr("Yes") : tr("Not yet")}</span></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
		<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 flex flex-wrap items-end gap-3" onsubmit={createOffline}>
			<label class="vstack gap-1 small grow min-w-48">{tr("Title")}<input class="input w-full" bind:value={offlineTitle} placeholder={tr("New offline assignment")} required maxlength="200" /></label>
			<label class="vstack gap-1 small">{tr("Out of")}<input class="input w-24 tabular" type="number" min="0.01" max="10000" step="any" bind:value={offlineMax} required /></label>
			<label class="vstack gap-1 small">{tr("Marked")}
				<select class="select w-auto" bind:value={offlineMode}><option value="individual">{tr("Student by student")}</option><option value="group">{tr("By group")}</option></select>
			</label>
			<label class="vstack gap-1 small">{tr("Due (optional)")}<input class="input w-auto" type="datetime-local" bind:value={offlineDue} /></label>
			{#if offlineMode === 'group'}{#key groupsChanged}<GroupSetPicker classroomId={topic.classroom_id} bind:value={offlineSet} name={offlineTitle} topicId={topic.id} suggest />{/key}{/if}
			<button class="btn btn-primary">{tr("Create offline assignment")}</button>
			{#if offlineError}<p class="m-0 w-full small text-error" role="alert">{offlineError}</p>{/if}
		</form>
		<TopicGroups classroomId={topic.classroom_id} topicId={topic.id} onchange={() => groupsChanged++} />
		<ClassActivities classroomId={topic.classroom_id} topicId={topic.id} />
		<details class="card card-border bg-base-100 shadow-sm p-4 sm:p-6">
			<summary><strong>{tr("Topic settings")}</strong></summary>
			<div style="margin-top:1rem"><SettingsEditor level="topic" value={topic.settings} onsave={saveSettings} {errors} /></div>
		</details>
	{/if}
</div>
