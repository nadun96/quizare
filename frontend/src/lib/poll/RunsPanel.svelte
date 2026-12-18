<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A poll's sessions (D-173): every time it was open, who took part and
	// their answers, kept when it closed; and running it again, fresh.
	import { api, ApiError } from '../api';
	import { confirmDialog } from '../ui/dialog.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { answerText, runCsv, type Run, type RunReport } from './runs';

	let { pollId, status, onchange }: { pollId: string; status: string; onchange?: () => void } = $props();
	let runs = $state<Run[]>([]);
	let open = $state<RunReport | null>(null);
	let busy = $state(false);
	const when = (s: string | null) => (s ? new Date(s).toLocaleString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' }) : '');

	async function load() {
		runs = (await api.get<{ runs: Run[] }>(`/api/teacher/polls/${pollId}/runs`)).runs;
	}
	$effect(() => {
		void status;
		if (pollId) load().catch(() => {});
	});
	async function show(r: Run) {
		open = open?.id === r.id ? null : await api.get<RunReport>(`/api/teacher/poll-runs/${r.id}`);
	}
	async function again() {
		if (!(await confirmDialog({ title: tr("Run the poll again?"), body: tr("It opens with nobody in it and no answers. This session’s answers stay in its report below."), confirm: tr("Run again") }))) return;
		busy = true;
		try {
			await api.post(`/api/teacher/polls/${pollId}/runs`);
			toast(tr("A new session has started"));
			await load();
			onchange?.();
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	function download(r: RunReport) {
		const url = URL.createObjectURL(new Blob(['\ufeff' + runCsv(r)], { type: 'text/csv' }));
		const a = document.createElement('a');
		a.href = url;
		a.download = `${r.title} - session ${r.n}.csv`;
		a.click();
		URL.revokeObjectURL(url);
	}
</script>

<div class="vstack">
	<div class="flex flex-wrap items-center gap-2">
		<p class="m-0 small muted grow">{tr("Each time the poll is open is a session. When it closes, who took part and their answers are kept with it.")}</p>
		{#if status === 'closed'}<button class="btn btn-primary btn-sm" disabled={busy} onclick={again}><Icon name="play" size={15} />{tr("Run again")}</button>{/if}
	</div>
	<div class="card card-border bg-base-100 table-wrap">
		<table class="table table-sm">
			<thead><tr><th>{tr("Session")}</th><th>{tr("Started")}</th><th>{tr("Ended")}</th><th>{tr("People")}</th><th>{tr("Answers")}</th><th><span class="sr-only">{tr("Report")}</span></th></tr></thead>
			<tbody>
				{#each runs as r (r.id)}
					<tr>
						<td class="tabular">{r.n}</td><td class="small">{when(r.started_at)}</td><td class="small">{r.ended_at ? when(r.ended_at) : tr("open now")}</td>
						<td class="tabular">{r.participants}</td><td class="tabular">{r.answers}</td>
						<td class="text-right">{#if r.kept}<button class="btn btn-xs" onclick={() => show(r)} aria-expanded={open?.id === r.id}>{tr("Report")}</button>{:else if r.ended_at}<span class="text-xs muted">{tr("from before sessions were kept")}</span>{/if}</td>
					</tr>
				{:else}<tr><td colspan="6" class="muted">{tr("Not run yet.")}</td></tr>{/each}
			</tbody>
		</table>
	</div>
	{#if open}
		{@const r = open}
		<section class="card card-border bg-base-100 p-3 vstack gap-2" aria-label={tr("Session {0}", [r.n])}>
			<div class="flex items-center gap-2"><h3 class="m-0 grow text-base">{tr("Session {0}", [r.n])}</h3><a class="btn btn-sm" href={'/t/paper/run/' + r.id} target="_blank" rel="noopener"><Icon name="table" size={14} />{tr("Print papers")}</a><button class="btn btn-sm" onclick={() => download(r)}><Icon name="download" size={14} />{tr("CSV")}</button></div>
			<div class="table-wrap">
				<table class="table table-xs">
					<thead><tr><th>{tr("Name")}</th>{#each r.questions as q (q.id)}<th class="max-w-48 truncate" title={q.text}>{q.text}</th>{/each}<th>{tr("Score")}</th></tr></thead>
					<tbody>
						{#each r.people as p (p.id)}<tr><td class="whitespace-nowrap">{p.name || tr("Anonymous")}</td>{#each r.questions as q (q.id)}<td class="max-w-48 truncate">{answerText(p.answers[q.id], q)}</td>{/each}<td class="tabular">{p.score}</td></tr>{/each}
					</tbody>
				</table>
			</div>
		</section>
	{/if}
</div>
