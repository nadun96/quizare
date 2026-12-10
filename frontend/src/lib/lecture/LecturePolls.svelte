<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A lecture presentation's polls and whiteboards (D-176), for its teacher:
	// make one for the whole class, individuals or groups, with or without a
	// whiteboard; open, present and close them while presenting.
	import { api, ApiError } from '../api';
	import { DEFAULT_SETTINGS } from '../poll/scoring';
	import type { Poll } from '../poll/types';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { MODES, modeOf, settingsFor, type LectureMode } from './lecture';

	let { presentationId, compact = false }: { presentationId: string; compact?: boolean } = $props();
	let polls = $state<Poll[]>([]);
	let title = $state('');
	let mode = $state<LectureMode>('class');
	let board = $state(false);
	let busy = $state(false);

	async function load() {
		polls = (await api.get<{ polls: Poll[] }>(`/api/teacher/polls?presentation_id=${presentationId}&size=50&sort=created&dir=desc`)).polls;
	}
	$effect(() => {
		if (presentationId) load().catch(() => {});
	});
	async function run(f: () => Promise<unknown>, done?: string) {
		busy = true;
		try {
			await f();
			if (done) toast(done);
			await load();
		} catch (e) {
			toast(e instanceof ApiError ? (Object.values(e.fields ?? {})[0] ?? e.message) : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	function make(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			const p = await api.post<Poll>('/api/teacher/polls', { title, presentation_id: presentationId, settings: { ...DEFAULT_SETTINGS, ...settingsFor(mode) } });
			if (board) await api.put(`/api/teacher/polls/${p.id}/board/access`, { open: true, mode: 'everyone' });
			title = '';
			window.open('/t/polls/' + p.id, '_blank');
		}, tr("Made. Add its questions in the tab that opened."));
	}
	const setStatus = (p: Poll, status: string) => run(() => api.post(`/api/teacher/polls/${p.id}/status`, { status }), status === 'open' ? tr("Open: students following the presentation see it") : tr("Closed"));
	const label = (m: LectureMode) => MODES.find((x) => x.v === m)?.label ?? m;
</script>

<section class="card card-border bg-base-100 p-4 vstack gap-2" aria-labelledby="lp-h">
	<h2 id="lp-h" class="m-0 text-base flex items-center gap-2"><Icon name="chart" size={16} />{tr("Polls and whiteboards")}</h2>
	{#if !compact}<p class="m-0 small muted">{tr("Questions and a shared whiteboard for this lecture, for the whole class, each student, or the course’s groups. Students following the presentation see an open one straight away.")}</p>{/if}
	{#if polls.length}
		<ul class="m-0 p-0 list-none vstack gap-1">
			{#each polls as p (p.id)}
				<li class="flex flex-wrap items-center gap-2 small">
					<a class="grow min-w-0 truncate font-semibold" href={'/t/polls/' + p.id} target="_blank" rel="noopener">{p.title}</a>
					<span class="badge badge-soft badge-sm">{tr(label(modeOf(p)))}</span>
					{#if p.board_open}<span class="badge badge-soft badge-sm"><Icon name="brush" size={11} />{tr("whiteboard")}</span>{/if}
					{#if p.status === 'open'}
						<a class="btn btn-xs btn-primary" href={`/t/polls/${p.id}/present`} target="_blank" rel="noopener">{tr("Present")}</a>
						<button class="btn btn-xs" disabled={busy} onclick={() => setStatus(p, 'closed')}>{tr("Close")}</button>
					{:else}
						<button class="btn btn-xs" disabled={busy} onclick={() => setStatus(p, 'open')}>{p.status === 'closed' ? tr("Reopen") : tr("Open")}</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	<form class="flex flex-wrap items-end gap-2" onsubmit={make}>
		<input class="input input-sm grow min-w-40" bind:value={title} required maxlength="200" placeholder={tr("New poll or whiteboard title")} aria-label={tr("Title")} />
		<select class="select select-sm w-auto" bind:value={mode} aria-label={tr("Who takes part")}>{#each MODES as m (m.v)}<option value={m.v} title={tr(m.hint)}>{tr(m.label)}</option>{/each}</select>
		<label class="flex items-center gap-1 small pb-1"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={board} />{tr("Whiteboard")}</label>
		<button class="btn btn-sm btn-primary" disabled={busy}>{tr("Make")}</button>
	</form>
</section>
