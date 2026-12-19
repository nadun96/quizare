<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// The exams made from a poll (D-181).
	import { api } from '../api';
	import type { Quiz } from '../types';
	import { count } from '../words';
	import Icon from '../ui/Icon.svelte';

	let { pollId, version = 0 }: { pollId: string; version?: number } = $props();
	let exams = $state<Quiz[]>([]);
	$effect(() => {
		void version;
		api.get<{ exams: Quiz[] }>('/api/teacher/polls/' + pollId + '/exams').then((r) => (exams = r.exams)).catch(() => {});
	});
</script>

{#if exams.length}
	<section class="card card-border bg-base-100 p-4 shadow-sm" aria-label={tr("Exams from this poll")}>
		<h2 class="m-0 mb-2 text-base font-semibold">{tr("Exams from this poll")}</h2>
		<ul class="list-none m-0 p-0 grid grid-cols-1 gap-2">
			{#each exams as q (q.id)}
				<li class="flex flex-wrap items-center gap-2"><Icon name="check-circle" size={16} /><a class="link font-semibold" href={'/t/quizzes/' + q.id}>{q.title}</a>
					<span class="small muted">{count(q.question_count, 'question')} · {count(q.total_marks, 'mark')}{q.created_at ? ' · ' + new Date(q.created_at).toLocaleDateString(localeTag()) : ''}</span>
					{#if q.status !== 'ready'}<span class="badge badge-soft badge-sm">{tr(q.status)}</span>{/if}</li>
			{/each}
		</ul>
	</section>
{/if}
