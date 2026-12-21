<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A classroom's meetings (D-168): every meeting made for it, by any of its
	// teachers; opening one; who came; ending, archiving, bringing back and
	// deleting (the host's, D-149), like a topic's quizzes by status.
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../api';
	import { deleteDialog } from '../archive/archive';
	import TopicSelect from '../classroom/TopicSelect.svelte';
	import { Paged } from '../paged.svelte';
	import { confirmDialog } from '../ui/dialog.svelte';
	import Icon from '../ui/Icon.svelte';
	import ListSearch from '../ui/ListSearch.svelte';
	import Pager from '../ui/Pager.svelte';
	import SortHeader from '../ui/SortHeader.svelte';
	import { toast } from '../ui/toast.svelte';
	import { meetingState, type ClassMeeting } from './classMeetings';
	import type { Meeting } from './mesh';

	let { classroomId }: { classroomId: string } = $props();
	let view = $state<'' | 'archived'>('');
	let status = $state('');
	const list = new Paged<ClassMeeting>(() => `/api/teacher/classrooms/${classroomId}/meetings`, 'meetings', { sort: 'created', desc: true, filters: () => ({ view, status }) });
	let title = $state('');
	let topicId = $state<string | null>(null);
	let busy = $state('');
	let open = $state('');
	let who = $state<{ user_id: string; name: string; first_joined: string; last_seen: string; joins: number; online: boolean }[]>([]);

	$effect(() => {
		if (classroomId) list.load();
	});
	const when = (s?: string | null) => (s ? new Date(s).toLocaleString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' }) : '');
	const minutes = (a: string, b: string) => Math.max(0, Math.round((new Date(b).getTime() - new Date(a).getTime()) / 60000));

	async function run(id: string, done: string, f: () => Promise<unknown>) {
		busy = id;
		try {
			await f();
			toast(tr(done));
			await list.load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = '';
		}
	}
	async function make(e: SubmitEvent) {
		e.preventDefault();
		busy = 'new';
		try {
			const m = await api.post<Meeting>('/api/teacher/meetings', { title, classroom_id: classroomId, topic_id: topicId });
			goto('/m/' + m.code);
		} catch (err) {
			toast(err instanceof ApiError ? (Object.values(err.fields ?? {})[0] ?? err.message) : tr("That didn’t work. Try again."), 'error');
			busy = '';
		}
	}
	async function attendance(m: ClassMeeting) {
		if (open === m.id) return (open = '');
		try {
			who = (await api.get<{ attendance: typeof who }>(`/api/teacher/meetings/${m.id}/attendance`)).attendance;
			open = m.id;
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work. Try again."), 'error');
		}
	}
	async function end(m: ClassMeeting) {
		if (await confirmDialog({ title: tr("End “{0}”?", [m.title]), body: tr("Everyone in it leaves, and it can’t be joined again."), confirm: tr("End meeting"), danger: true }))
			run(m.id, 'Meeting ended', () => api.post(`/api/teacher/meetings/${m.id}/end`));
	}
	const archive = (m: ClassMeeting) => run(m.id, 'Moved to the archive', () => api.post(`/api/teacher/archive/meeting/${m.id}`));
	const restore = (m: ClassMeeting) => run(m.id, 'Brought back', () => api.post(`/api/teacher/archive/meeting/${m.id}/restore`));
	async function remove(m: ClassMeeting) {
		const d = deleteDialog('meeting', m.title);
		if (await confirmDialog({ ...d, title: tr(d.title), body: tr(d.body), confirm: tr(d.confirm) })) run(m.id, 'Deleted', () => api.del(`/api/teacher/archive/meeting/${m.id}`));
	}
	import ViewToggle from '$lib/ui/ViewToggle.svelte';
	import { views } from '$lib/ui/views.svelte';
</script>

<div class="vstack">
	<form class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 flex-row flex-wrap items-center gap-2" onsubmit={make}>
		<input class="input flex-1 min-w-48" bind:value={title} placeholder={tr("New meeting title")} required maxlength="120" aria-label={tr("Meeting title")} />
		<TopicSelect {classroomId} bind:value={topicId} />
		<button class="btn btn-primary" disabled={busy === 'new'}><Icon name="video" size={16} />{tr("Open meeting")}</button>
	</form>
	<p class="m-0 small muted">{tr("A video call for you and the classroom’s students. Who joins counts in the Attendance tab.")}</p>

	<div class="row">
		<ListSearch {list} placeholder={tr("Search meetings")} label={tr("Search meetings")} />
		<select class="select select-sm w-auto" bind:value={status} onchange={() => list.refilter()} aria-label={tr("Status")}>
			<option value="">{tr("All statuses")}</option><option value="open">{tr("open")}</option><option value="ended">{tr("ended")}</option>
		</select>
		<select class="select select-sm w-auto" bind:value={view} onchange={() => { open = ''; list.refilter(); }} aria-label={tr("Show")}>
			<option value="">{tr("Current")}</option><option value="archived">{tr("Archived")}</option>
		</select>
		<span class="spacer"></span><ViewToggle name="class-meetings" />
	</div>

	<div class="card card-border bg-base-100 shadow-sm table-wrap">
		<table class="table table-sm" class:as-cards={views.of('class-meetings') === 'cards'}>
			<thead><tr>
				<th><SortHeader {list} key="title" label={tr("Meeting")} /></th><th>{tr("Topic")}</th><th>{tr("Host")}</th>
				<th><SortHeader {list} key="created" label={tr("Started")} /></th><th><SortHeader {list} key="status" label={tr("Status")} /></th><th>{tr("Came")}</th><th><span class="sr-only">{tr("Actions")}</span></th>
			</tr></thead>
			<tbody>
				{#each list.rows as m (m.id)}
					{@const st = meetingState(m)}
					<tr>
						<td class="min-w-40">{#if m.status === 'open' && !m.archived_at}<a href={'/m/' + m.code}>{m.title}</a>{:else}<a href={'/t/meetings/' + m.id}>{m.title}</a>{/if}</td>
						<td data-label={tr("Topic")}>{m.topic || '—'}</td>
						<td class="whitespace-nowrap" data-label={tr("Host")}>{m.mine ? tr("You") : m.host_name}</td>
						<td class="whitespace-nowrap small" data-label={tr("Started")}>{when(m.created_at)}</td>
						<td data-label={tr("Status")}><span class="badge badge-soft badge-sm {st.tone}">{tr(st.label)}</span></td>
						<td class="tabular" data-label={tr("Came")}><button class="link" onclick={() => attendance(m)} aria-expanded={open === m.id}>{m.attended}</button></td>
						<td class="actions whitespace-nowrap text-right">
							{#if m.status === 'open' && !m.archived_at}<a class="btn btn-xs btn-primary" href={'/m/' + m.code}>{tr("Join")}</a>{/if}
							{#if m.mine}
								{#if m.archived_at}
									<button class="btn btn-xs" disabled={busy === m.id} onclick={() => restore(m)} aria-label={tr("Bring back {0}", [m.title])}><Icon name="undo" size={13} />{tr("Bring back")}</button>
									<button class="btn btn-xs btn-error btn-outline" disabled={busy === m.id} onclick={() => remove(m)} aria-label={tr("Delete {0}", [m.title])}><Icon name="trash" size={13} />{tr("Delete")}</button>
								{:else if m.status === 'open'}
									<button class="btn btn-xs" disabled={busy === m.id} onclick={() => end(m)}>{tr("End")}</button>
								{:else}
									<button class="btn btn-xs" disabled={busy === m.id} onclick={() => archive(m)} aria-label={tr("Archive {0}", [m.title])}><Icon name="archive" size={13} />{tr("Archive")}</button>
								{/if}
							{/if}
						</td>
					</tr>
					{#if open === m.id}
						<tr><td colspan="7" class="bg-base-200/50">
							{#if who.length}
								<ul class="m-0 p-0 list-none grid grid-cols-1 gap-1 small">
									{#each who as a (a.user_id)}<li class="flex flex-wrap gap-2"><strong>{a.name || '—'}</strong><span class="muted">{when(a.first_joined)} · {tr("{0} min", [minutes(a.first_joined, a.last_seen)])}{#if a.joins > 1} · {tr("joined {0} times", [a.joins])}{/if}</span>{#if a.online}<span class="badge badge-success badge-soft badge-xs">{tr("in now")}</span>{/if}</li>{/each}
								</ul>
							{:else}<span class="small muted">{tr("Nobody has joined.")}</span>{/if}
						</td></tr>
					{/if}
				{:else}
					<tr><td colspan="7" class="muted">{list.q || status ? tr("No meetings match.") : view === 'archived' ? tr("Nothing archived.") : tr("No meetings yet.")}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
	<Pager {list} label={tr("Meetings")} />
	{#if view === ''}<p class="m-0 text-xs muted">{tr("Ended meetings you hosted can be archived: out of this list, kept in the attendance report. Delete them from the archive.")}</p>{/if}
</div>
