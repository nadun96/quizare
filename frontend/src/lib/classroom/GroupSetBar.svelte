<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A purpose, above its groups' cards (D-187, D-192): where it stands,
	// ending joining or voting, more time, its topics, renaming, copying and
	// deleting it.
	import { api } from '$lib/api';
	import { confirmDialog, promptDialog } from '$lib/ui/dialog.svelte';
	import RowMenu from '$lib/ui/RowMenu.svelte';
	import { courseTopics, type TopicGroup } from './topics';
	import { phaseText, TIMES, type GroupSet } from './groupsets';

	let { set, students, busy, oncopy, run }: { set: GroupSet; students: number; busy: boolean; oncopy: () => void; run: (act: () => Promise<unknown>, done?: string) => void } = $props();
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
		if (await confirmDialog({ title: tr("Delete “{0}” and its groups?", [set.name]), body: tr("The students stay in the course. Groups an assignment or presentation uses can’t be deleted."), confirm: tr("Delete groups"), danger: true }))
			run(() => api.del(`/api/teacher/group-sets/${set.id}`), tr("Deleted"));
	}
	async function rename() {
		const name = await promptDialog({ title: tr("Rename “{0}”", [set.name]), body: tr("The groups under it keep their names."), label: tr("What are these groups for?"), value: set.name, maxlength: 50 });
		if (name?.trim() && name.trim() !== set.name) run(() => api.patch(`/api/teacher/group-sets/${set.id}`, { name }), tr("Saved"));
	}
	// Attaching to topics: their activities are offered these groups first.
	let topics = $state<TopicGroup[] | null>(null); // open while not null
	let ticked = $state<string[]>([]);
	async function attach() {
		ticked = set.topics.map((t) => t.id);
		topics = await courseTopics(set.classroom_id).catch(() => []);
	}
	function saveTopics() {
		topics = null;
		run(() => api.patch(`/api/teacher/group-sets/${set.id}`, { topic_ids: ticked }), tr("Saved"));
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
	<RowMenu hint={tr("More actions for {0}", [set.name])} actions={[
		{ label: 'Rename', icon: 'pencil', onclick: rename },
		{ label: 'Copy these groups', icon: 'copy', onclick: oncopy },
		{ label: 'Delete these groups', icon: 'trash', danger: true, onclick: remove }
	]} />
</div>
<div class="small muted flex flex-wrap items-center gap-1">
	{#if set.topics.length}{tr("For the topics")}{#each set.topics as t (t.id)}<a class="badge badge-ghost h-auto" href={'/t/topics/' + t.id}>{t.name}</a>{/each}{:else}{tr("Not attached to a topic. Any activity in the course can use these groups.")}{/if}
	{#if set.uses}<span>· {set.uses === 1 ? tr("used by 1 assignment or presentation") : tr("used by {0} assignments and presentations", [set.uses])}</span>{/if}
	{#if !topics}<button class="btn btn-ghost btn-xs" disabled={busy} onclick={attach}>{set.topics.length ? tr("Change topics") : tr("Attach to topics")}</button>{/if}
</div>
{#if topics}
	<div class="rounded-box border border-base-300 bg-base-100 p-4 vstack gap-3" role="group" aria-label={tr("Topics these groups are for")}>
		<p class="m-0 small muted">{tr("Activities in the topics you tick are offered these groups first. Other topics can still choose them.")}</p>
		{#each topics as g (g.module.id)}
			<fieldset class="m-0 p-0 border-0 vstack gap-1">
				<legend class="small font-semibold">{g.module.name}</legend>
				{#each g.topics as t (t.id)}<label class="flex items-center gap-2 small"><input type="checkbox" class="checkbox checkbox-sm" value={t.id} bind:group={ticked} />{t.name}</label>{/each}
			</fieldset>
		{:else}<p class="m-0 small">{tr("This course has no topics yet. Add them on the Content tab.")}</p>{/each}
		<div class="flex gap-2">{#if topics.length}<button class="btn btn-primary btn-sm" disabled={busy} onclick={saveTopics}>{tr("Save")}</button>{/if}<button class="btn btn-ghost btn-sm" onclick={() => (topics = null)}>{tr("Cancel")}</button></div>
	</div>
{/if}
