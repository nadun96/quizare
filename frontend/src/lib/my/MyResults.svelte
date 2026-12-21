<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The dashboard's results (D-185): choose a course, see them by lesson,
	// topic or module.
	import { api } from '$lib/api';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import ResultsByPart from './ResultsByPart.svelte';
	import type { ClassroomWork } from './classroomWork';

	let courses = $state<{ classroom_id: string; name: string; status: string }[] | null>(null);
	let chosen = $state('');
	let work = $state<ClassroomWork | null>(null);
	let failed = $state(false);

	$effect(() => {
		api.get<{ classrooms: { classroom_id: string; name: string; status: string }[] }>('/api/my/classrooms?size=100&sort=name').then(
			(r) => {
				courses = (r.classrooms ?? []).filter((c) => c.status === 'active');
				chosen = courses[0]?.classroom_id ?? '';
			},
			() => (courses = [])
		);
	});
	$effect(() => {
		const id = chosen;
		if (!id) return;
		work = null;
		failed = false;
		api.get<ClassroomWork>(`/api/my/classrooms/${id}/work`).then((w) => id === chosen && (work = w), () => id === chosen && (failed = true));
	});
</script>

{#if courses?.length}
	<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-5 vstack gap-3" aria-labelledby="dash-results">
		<div class="flex flex-wrap items-center gap-2">
			<h2 id="dash-results" class="m-0 text-lg grow">{tr("Your results")}</h2>
			{#if courses.length > 1}
				<select class="select select-sm w-full sm:w-64" bind:value={chosen} aria-label={tr("Course")}>{#each courses as c (c.classroom_id)}<option value={c.classroom_id}>{c.name}</option>{/each}</select>
			{:else}<a href={'/my/classrooms/' + courses[0].classroom_id}>{courses[0].name}</a>{/if}
		</div>
		{#if failed}<p class="m-0 small muted">{tr("The results didn’t load")}</p>
		{:else if !work}<Skeleton card={false} lines={3} />
		{:else}<ResultsByPart completed={work.completed} course={work.name} />{/if}
	</section>
{:else if courses}
	<div class="card card-border bg-base-100"><EmptyState icon="chart" title={tr("No results yet")}>{tr("Join a course first. Your marks show here once your teacher releases them.")}</EmptyState></div>
{/if}
