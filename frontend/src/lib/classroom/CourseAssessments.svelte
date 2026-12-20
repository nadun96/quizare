<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A course's assessments (D-172): quizzes, tutorials, polls, group
	// presentations, meetings, readings and offline assignments in one list,
	// with how often each ran and where its sessions, reports and attendance are.
	import { api } from '../api';
	import Icon from '../ui/Icon.svelte';
	import { hrefOf, kindOf, KINDS, matches, type Assessment } from './assessments';

	import { presentUrl } from './standings';

	let { classroomId }: { classroomId: string } = $props();
	let list = $state<Assessment[] | null>(null);
	let kind = $state('');
	let q = $state('');
	let archived = $state(false);
	$effect(() => {
		if (classroomId) api.get<{ assessments: Assessment[] }>(`/api/teacher/classrooms/${classroomId}/assessments`).then((r) => (list = r.assessments), () => (list = []));
	});
	const shown = $derived((list ?? []).filter((a) => (!kind || a.kind === kind) && (archived || !a.archived) && matches(a, q)));
	const counts = $derived(Object.fromEntries(KINDS.map((k) => [k.v, (list ?? []).filter((a) => a.kind === k.v).length])));
	const when = (s: string | null) => (s ? new Date(s).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' }) : '');
</script>

<div class="vstack">
	<p class="m-0 small muted">{tr("Everything students do in this course. Each opens its sessions and reports; who came is in the Attendance tab, and marks in Results.")}</p>
	<div class="flex flex-wrap items-center gap-2">
		<input class="input input-sm w-full sm:w-64" type="search" bind:value={q} placeholder={tr("Search assessments")} aria-label={tr("Search assessments")} />
		<div class="join flex-wrap" role="group" aria-label={tr("Kind")}>
			<button class="btn btn-sm join-item" class:btn-primary={!kind} onclick={() => (kind = '')}>{tr("All")} ({list?.length ?? 0})</button>
			{#each KINDS.filter((k) => counts[k.v]) as k (k.v)}<button class="btn btn-sm join-item" class:btn-primary={kind === k.v} onclick={() => (kind = k.v)}>{tr(k.label)} ({counts[k.v]})</button>{/each}
		</div>
		<label class="flex items-center gap-2 small"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={archived} />{tr("Show archived")}</label>
		<a class="btn btn-sm ml-auto" href={presentUrl(classroomId)}><Icon name="trophy" size={15} />{tr("Present group results")}</a>
	</div>
	<div class="card card-border bg-base-100 shadow-sm table-wrap">
		<table class="table table-sm">
			<thead><tr><th>{tr("Assessment")}</th><th>{tr("Kind")}</th><th>{tr("Topic")}</th><th>{tr("Status")}</th><th>{tr("Sessions")}</th><th>{tr("People")}</th><th>{tr("Last")}</th></tr></thead>
			<tbody>
				{#each shown as a (a.kind + a.id)}
					{@const k = kindOf(a.kind)}
					<tr>
						<td class="min-w-48"><a href={hrefOf(a, classroomId)}>{a.title}</a>{#if a.archived} <span class="badge badge-soft badge-xs">{tr("archived")}</span>{/if}</td>
						<td class="whitespace-nowrap"><span class="flex items-center gap-1"><Icon name={k.icon} size={14} />{tr(k.label)}</span></td>
						<td class="small">{a.topic ? `${a.module} · ${a.topic}` : '—'}</td>
						<td class="small">{tr(a.status)}</td>
						<td class="tabular">{a.sessions || '—'}</td>
						<td class="tabular">{a.people}</td>
						<td class="small whitespace-nowrap">{when(a.last_at)}</td>
					</tr>
				{:else}
					<tr><td colspan="7" class="muted">{list === null ? tr("Loading…") : q || kind ? tr("Nothing matches.") : tr("No assessments yet. Add them under Modules & topics.")}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>
