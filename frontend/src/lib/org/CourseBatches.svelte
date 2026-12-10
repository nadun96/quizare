<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The batches a course is taught to (D-171): linking one enrols its
	// students, and students who join the batch later are enrolled too.
	import { api, ApiError } from '../api';
	import { confirmDialog } from '../ui/dialog.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import { batchLabel, type BatchRef } from './org';

	let { classroomId, onchange }: { classroomId: string; onchange?: () => void } = $props();
	let linked = $state<BatchRef[]>([]);
	let all = $state<BatchRef[]>([]);
	let pick = $state('');
	let busy = $state(false);
	const base = $derived(`/api/teacher/classrooms/${classroomId}/batches`);
	const free = $derived(all.filter((b) => !linked.some((l) => l.id === b.id)));

	async function load() {
		const [l, a] = await Promise.all([api.get<{ batches: BatchRef[] }>(base), api.get<{ batches: BatchRef[] }>('/api/teacher/batches')]);
		linked = l.batches;
		all = a.batches;
	}
	$effect(() => {
		if (classroomId) load().catch(() => {});
	});
	async function run(f: () => Promise<unknown>, done: string) {
		busy = true;
		try {
			await f();
			toast(done);
			await load();
			onchange?.();
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	const link = () => pick && run(async () => { await api.put(`${base}/${pick}`); pick = ''; }, tr("Batch added; its students are enrolled"));
	async function unlink(b: BatchRef) {
		if (await confirmDialog({ title: tr("Stop teaching “{0}” here?", [b.name]), body: tr("Its students stay enrolled; remove anyone who shouldn’t stay. New members of the batch won’t be added any more."), confirm: tr("Remove batch") }))
			run(() => api.del(`${base}/${b.id}`), tr("Batch removed"));
	}
</script>

{#if all.length || linked.length}
	<section class="card card-border bg-base-100 shadow-sm p-4 sm:p-6 vstack gap-2" aria-labelledby="batches-h">
		<h2 id="batches-h" class="m-0 text-base flex items-center gap-2"><Icon name="users" size={16} />{tr("Batches")}</h2>
		<p class="m-0 small muted">{tr("Students of these batches are enrolled automatically, and so are students who join them later. The join code still works for anyone else.")}</p>
		{#if linked.length}
			<ul class="m-0 p-0 list-none flex flex-wrap gap-2">
				{#each linked as b (b.id)}
					<li class="badge badge-lg badge-soft gap-2">{batchLabel(b)} <span class="text-xs muted">{b.path} · {b.students}</span><button class="btn btn-ghost btn-xs" disabled={busy} onclick={() => unlink(b)} aria-label={tr("Remove {0}", [b.name])}><Icon name="x" size={12} /></button></li>
				{/each}
			</ul>
		{/if}
		{#if free.length}
			<div class="flex flex-wrap items-center gap-2">
				<select class="select select-sm w-auto max-w-full" bind:value={pick} aria-label={tr("Batch")}><option value="">{tr("Add a batch…")}</option>{#each free as b (b.id)}<option value={b.id}>{b.path} · {batchLabel(b)} ({b.students})</option>{/each}</select>
				<button class="btn btn-sm" disabled={!pick || busy} onclick={link}>{tr("Add")}</button>
			</div>
		{/if}
	</section>
{/if}
