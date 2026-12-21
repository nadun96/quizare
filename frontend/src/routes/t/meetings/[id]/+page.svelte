<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// One of the teacher's meetings, also after it ended (D-199): when it was
	// and who came. Meetings are never recorded; the page says so.
	import { page } from '$app/state';
	import { api, ApiError } from '$lib/api';
	import { requireRole } from '$lib/guard.svelte';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';

	type Meeting = { id: string; title: string; host_name?: string; code: string; classroom_id: string | null; status: string; created_at: string; ended_at?: string; online: number };
	type Row = { user_id: string; name: string; first_joined: string; last_seen: string; joins: number; online: boolean };

	const ready = requireRole('teacher');
	const id = $derived(page.params.id ?? '');
	let data = $state<{ meeting: Meeting; attendance: Row[] } | null>(null);
	let problem = $state('');
	$effect(() => {
		if (!ready() || !id) return;
		api.get<{ meeting: Meeting; attendance: Row[] }>(`/api/teacher/meetings/${id}/attendance`).then(
			(r) => (data = r),
			(e) => (problem = e instanceof ApiError && e.status === 404 ? tr("This meeting isn’t here any more, or it isn’t yours.") : tr("The meeting didn’t load. Try again."))
		);
	});
	const when = (s: string) => new Date(s).toLocaleString(localeTag(), { dateStyle: 'medium', timeStyle: 'short' });
</script>

<svelte:head><title>{data?.meeting.title ?? tr("Meeting")}</title></svelte:head>

<div class="page-container vstack">
	<p class="small m-0"><a href="/t/meetings">{tr("← Meetings")}</a>{' · '}<a href="/t/archive?kind=meeting">{tr("Past sessions")}</a></p>
	{#if problem}<p class="alert alert-soft alert-warning">{problem}</p>
	{:else if !data}<Skeleton lines={5} />
	{:else}
		{@const m = data.meeting}
		<div class="flex flex-wrap items-center gap-3">
			<h1 class="m-0 break-words">{m.title}</h1>
			<span class="badge badge-soft" class:ok={m.status === 'open'}>{m.status === 'open' ? tr("Open") : tr("Ended")}</span>
			<span class="spacer"></span>
			{#if m.status === 'open'}<a class="btn btn-primary" href={'/m/' + m.code}><Icon name="video" size={16} />{tr("Join")}</a>{/if}
		</div>
		<p class="m-0 muted">{when(m.created_at)}{#if m.ended_at}{' – '}{when(m.ended_at)}{/if}{#if m.host_name}{' · '}{tr("Host: {0}", [m.host_name])}{/if}</p>
		<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack" aria-labelledby="came">
			<h2 id="came" class="m-0 text-lg">{tr("Who came")} <span class="badge badge-soft tabular">{data.attendance.length}</span></h2>
			{#if !data.attendance.length}<EmptyState icon="users" title={tr("Nobody joined")}>{tr("People show here once they join the meeting.")}</EmptyState>
			{:else}
				<div class="table-wrap">
					<table class="table table-sm">
						<thead><tr><th>{tr("Name")}</th><th>{tr("First joined")}</th><th>{tr("Last seen")}</th><th class="text-right">{tr("Joins")}</th></tr></thead>
						<tbody>
							{#each data.attendance as a (a.user_id)}
								<tr><td>{a.name}{#if a.online}{' '}<span class="badge badge-soft badge-xs ok">{tr("In now")}</span>{/if}</td><td class="tabular whitespace-nowrap">{when(a.first_joined)}</td><td class="tabular whitespace-nowrap">{a.online ? '—' : when(a.last_seen)}</td><td class="tabular text-right">{a.joins}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</section>
		<p class="small muted m-0"><Icon name="info" size={14} /> {tr("Meetings have no recording: video goes straight between the people in the call. To record a lesson, hold it as a tutoring session.")}</p>
	{/if}
</div>
