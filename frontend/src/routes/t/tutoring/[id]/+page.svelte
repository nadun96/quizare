<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A tutoring session's record for its teachers (D-199): who came and for
	// how long, its recordings while they last, and the chat.
	import { page } from '$app/state';
	import { ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import { auth } from '$lib/session.svelte';
	import { duration } from '$lib/tutorial/tutorial';
	import { TutorClient, tutoringConfig } from '$lib/tutoring/client';
	import RecordingsList from '$lib/tutoring/RecordingsList.svelte';
	import { audienceLabel, linkParts, type Attendee, type ChatMessage, type Recording, type TutoringSession } from '$lib/tutoring/types';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import { toast } from '$lib/ui/toast.svelte';

	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	const client = new TutorClient();
	const PAGE = 100;
	let s = $state<TutoringSession | null>(null);
	let came = $state<Attendee[] | null>(null);
	let recordings = $state<Recording[] | null>(null);
	let chat = $state<ChatMessage[] | null>(null);
	let more = $state(false);
	let busy = $state(false);
	let problem = $state('');

	const path = (rest: string) => `/api/sessions/${id}${rest}`;
	const loadRecordings = async () => (recordings = (await client.get<{ recordings: Recording[] }>(path('/recordings'))).recordings);
	async function loadChat() {
		busy = true;
		try {
			const before = chat?.[0]?.id ?? 0;
			const got = (await client.get<{ messages: ChatMessage[] }>(path(`/chat?limit=${PAGE}&before=${before}`))).messages;
			chat = [...got, ...(chat ?? [])];
			more = got.length === PAGE;
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("The chat didn’t load"), 'error');
		} finally {
			busy = false;
		}
	}
	$effect(() => {
		if (!ready() || !id) return;
		(async () => {
			if (!(await tutoringConfig()).enabled) return void (problem = tr("Tutoring isn't switched on for this platform."));
			s = await client.get<TutoringSession>(path('/summary'));
			const parts = await Promise.allSettled([client.get<{ attendance: Attendee[] }>(path('/attendance')).then((r) => (came = r.attendance ?? [])), loadRecordings(), loadChat()]);
			if (parts.some((p) => p.status === 'rejected')) toast(tr("Some details didn’t load. Reload the page to try again."), 'error');
		})().catch((e) => (problem = e instanceof ApiError && e.status === 404 ? tr("This session isn’t here any more, or it isn’t yours.") : e instanceof ApiError ? e.message : tr("The session didn’t load. Try again.")));
	});
	const when = (v: string) => new Date(v).toLocaleString(localeTag(), { dateStyle: 'medium', timeStyle: 'short' });
	const students = $derived((came ?? []).filter((a) => a.role === 'student').length);
	const started = $derived(s ? (s.started_at ?? s.scheduled_at ?? s.created_at) : '');
	const status = { open: 'Not started', live: 'Live', ended: 'Ended', cancelled: 'Cancelled' };
	const role = (r: string) => (r === 'teacher' ? tr("Teacher") : r === 'coteacher' ? tr("Co-teacher") : tr("Student"));
	const csv = () => client.download(path('/attendance?format=csv'), `attendance-${s?.join_code ?? id}.csv`).catch((e) => toast(e instanceof ApiError ? e.message : tr("Download failed"), 'error'));
</script>

<svelte:head><title>{s?.title ?? tr("Tutoring session")}</title></svelte:head>

<div class="page-container vstack">
	<p class="small m-0"><a href="/t/tutoring">{tr("← Tutoring")}</a>{' · '}<a href="/t/archive?kind=tutoring">{tr("Past sessions")}</a></p>
	{#if problem}<p class="alert alert-soft alert-warning">{problem}</p>
	{:else if !s}<Skeleton lines={6} />
	{:else}
		<div class="flex flex-wrap items-center gap-3">
			<h1 class="m-0 break-words">{s.title}</h1>
			<span class="badge badge-soft" class:danger={s.status === 'live'}>{tr(status[s.status])}</span>
			<span class="spacer"></span>
			{#if s.status === 'open' || s.status === 'live'}<a class="btn btn-primary" href={'/tutor/' + s.join_code}>{tr("Open")}</a>{/if}
		</div>
		<p class="m-0 muted">{s.classroom_name}{' · '}{when(started)}{#if s.ended_at}{' – '}{when(s.ended_at)}{/if}{#if s.started_at && s.ended_at}{' · '}{duration((Date.parse(s.ended_at) - Date.parse(s.started_at)) / 1000)}{/if}{#if s.teacher_id !== auth.user?.id}{' · '}{tr("Led by {0}", [s.teacher_name])}{/if}</p>

		<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="recs">
			<h2 id="recs" class="m-0 text-lg">{tr("Recordings")}</h2>
			{#if !recordings}<Skeleton card={false} lines={2} />
			{:else if recordings.length}<RecordingsList {client} {recordings} meId={auth.user?.id ?? ''} leadOf={(r) => r.lead} onchange={loadRecordings} />
			{:else}<p class="m-0">{tr("No recordings to watch.")}</p>{/if}
			<p class="small muted m-0">{tr("A recording is deleted 2 days after it ends. Download it before then to keep it.")}</p>
		</section>

		<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="came">
			<div class="flex flex-wrap items-center gap-2"><h2 id="came" class="m-0 text-lg">{tr("Who came")} {#if came}<span class="badge badge-soft tabular">{students === 1 ? tr("1 student") : tr("{0} students", [students])}</span>{/if}</h2><span class="spacer"></span>
				{#if came?.length}<button class="btn btn-sm" onclick={csv}><Icon name="download" size={14} />{tr("Download CSV")}</button>{/if}</div>
			{#if !came}<Skeleton card={false} lines={3} />
			{:else if !came.length}<EmptyState icon="users" title={tr("Nobody came")}>{tr("Attendance counts from when the session goes live.")}</EmptyState>
			{:else}
				<div class="table-wrap">
					<table class="table table-sm">
						<thead><tr><th>{tr("Name")}</th><th>{tr("Role")}</th><th>{tr("First joined")}</th><th>{tr("Last left")}</th><th class="text-right">{tr("Visits")}</th><th class="text-right">{tr("Time in it")}</th></tr></thead>
						<tbody>
							{#each came as a (a.user_id)}
								<tr><td>{a.name}</td><td>{role(a.role)}</td><td class="tabular whitespace-nowrap">{when(a.first_at)}</td><td class="tabular whitespace-nowrap">{a.last_left_at ? when(a.last_left_at) : a.online ? tr("In now") : '—'}</td><td class="tabular text-right">{a.visits}</td><td class="tabular text-right whitespace-nowrap">{duration(a.seconds)}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</section>

		<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="chat">
			<h2 id="chat" class="m-0 text-lg">{tr("Chat")}</h2>
			{#if !chat}<Skeleton card={false} lines={3} />
			{:else if !chat.length}<p class="m-0 muted">{tr("No messages were sent.")}</p>
			{:else}
				{#if more}<button class="btn btn-sm self-start" disabled={busy} onclick={loadChat}>{tr("Show earlier messages")}</button>{/if}
				<ol class="msgs">
					{#each chat as m (m.id)}
						{@const to = audienceLabel(m, auth.user?.id ?? '')}
						<li>
							<p class="small m-0"><strong>{m.name}</strong>{#if m.from_teacher}{' '}<span class="badge badge-soft badge-xs">{tr("teacher")}</span>{/if} <span class="muted">{when(m.created_at)}{#if to}{' · '}{tr(to)}{/if}</span></p>
							<p class="m-0 text">{#each linkParts(m.text) as p, i (i)}{#if p.href}<a href={p.href} target="_blank" rel="noopener noreferrer nofollow">{p.text}</a>{:else}{p.text}{/if}{/each}</p>
						</li>
					{/each}
				</ol>
			{/if}
		</section>
	{/if}
</div>

<style>
	.msgs { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.5rem; max-height: 32rem; overflow-y: auto; }
	.msgs li { padding: 0.4rem 0.6rem; border-radius: 0.6rem; background: var(--color-base-200); }
	.text { white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
