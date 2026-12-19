<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// One assessment's groups, above their cards (D-187): where they stand,
	// ending joining or voting, more time, deleting them.
	import { api } from '$lib/api';
	import { confirmDialog } from '$lib/ui/dialog.svelte';
	import RowMenu from '$lib/ui/RowMenu.svelte';
	import { phaseText, TIMES, type GroupSet } from './groupsets';

	let { set, students, busy, run }: { set: GroupSet; students: number; busy: boolean; run: (act: () => Promise<unknown>, done?: string) => void } = $props();
	const when = (s: string) => new Date(s).toLocaleString(localeTag(), { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
	const step = (minutes: number) => api.post(`/api/teacher/group-sets/${set.id}/step`, { phase: set.phase, minutes });
	async function next() {
		const ok = await confirmDialog(
			set.phase === 'joining'
				? { title: tr("End joining now?"), body: set.waiting ? tr("{0} students with no group yet are spread at random.", [set.waiting]) : tr("Everyone has a group."), confirm: tr("End joining") }
				: { title: tr("Settle the leaders now?"), body: tr("Groups without a leader get the member with the most votes, or one at random."), confirm: tr("Settle leaders") }
		);
		if (ok) run(() => step(0), tr("Done"));
	}
	function extend(e: Event & { currentTarget: HTMLSelectElement }) {
		const m = Number(e.currentTarget.value);
		e.currentTarget.value = '';
		if (m) run(() => step(m), tr("Saved"));
	}
	async function remove() {
		if (await confirmDialog({ title: tr("Delete the groups “{0}”?", [set.name]), body: tr("The students stay in the course. Groups an assessment uses can’t be deleted."), confirm: tr("Delete groups"), danger: true }))
			run(() => api.del(`/api/teacher/group-sets/${set.id}`), tr("Deleted"));
	}
</script>

<div class="flex flex-wrap items-center gap-2">
	<h2 class="m-0 text-base min-w-0 break-words">{set.name}</h2>
	<span class="badge badge-soft h-auto whitespace-normal {set.phase === 'done' ? 'badge-success' : 'badge-info'}">{phaseText(set, when)}</span>
	{#if set.phase === 'joining'}<span class="small muted">{tr("{0} of {1} have a group", [students - set.waiting, students])}</span>
	{:else if set.phase === 'leader' && set.leaders === 'vote'}<span class="small muted">{tr("{0} of {1} voted", [set.votes, students])}</span>{/if}
	<span class="grow"></span>
	{#if set.phase !== 'done'}
		<select class="select select-sm w-auto" value="" disabled={busy} aria-label={tr("Change the time left")} onchange={extend}>
			<option value="">{tr("Change the time…")}</option>
			{#each TIMES as t (t.v)}<option value={t.v}>{tr("{0} from now", [tr(t.label)])}</option>{/each}
		</select>
		<button class="btn btn-sm" disabled={busy} onclick={next}>{set.phase === 'joining' ? tr("End joining") : tr("Settle leaders")}</button>
	{/if}
	<RowMenu hint={tr("More actions for {0}", [set.name])} actions={[{ label: 'Delete these groups', icon: 'trash', danger: true, onclick: remove }]} />
</div>
