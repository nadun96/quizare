<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Sharing students out over the groups a purpose has (D-192): which
	// purpose, then everyone afresh or only those in none of its groups.
	import { ungrouped, type GroupsView } from './groups';

	type Body = { set_id: string; who: 'all' | 'ungrouped'; keep_leaders: boolean; balance: boolean };
	let { view, at, busy, onshare, oncancel }: { view: GroupsView; at: string; busy: boolean; onshare: (b: Body) => void; oncancel: () => void } = $props();
	// svelte-ignore state_referenced_locally
	let setId = $state(at);
	let who = $state<'all' | 'ungrouped'>('ungrouped');
	let keep = $state(true);
	let balance = $state(true);

	const groups = $derived(view.groups.filter((g) => (g.set_id ?? '') === setId));
	const left = $derived(ungrouped(view.students, groups).length);
	const joining = $derived(view.sets.find((s) => s.id === setId)?.phase === 'joining');
	const led = $derived(groups.some((g) => g.people.some((p) => p.role === 'leader')));
	const ready = $derived(groups.length > 0 && !joining && (who === 'all' ? view.students.length > 0 : left > 0));
</script>

<div class="card card-border bg-base-100 p-4 vstack gap-3" role="group" aria-label={tr("Share out students")}>
	<label class="vstack gap-1 small">{tr("To the groups for")}
		<select class="select select-sm w-auto max-w-full self-start" bind:value={setId}>
			<option value="">{tr("General groups")}</option>
			{#each view.sets as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
		</select>
	</label>
	{#if !groups.length}<p class="m-0 small text-warning">{tr("There are no groups here yet. Add some first.")}</p>
	{:else if joining}<p class="m-0 small text-warning">{tr("Students are still joining these groups. End joining first.")}</p>
	{:else}
		<fieldset class="vstack gap-2 m-0 p-0 border-0 small">
			<legend class="font-semibold pb-1">{tr("Who is shared out")}</legend>
			<label class="flex items-center gap-2"><input type="radio" class="radio radio-sm" value="ungrouped" bind:group={who} />{tr("Only students in none of these groups ({0})", [left])}</label>
			<label class="flex items-center gap-2"><input type="radio" class="radio radio-sm" value="all" bind:group={who} />{tr("All {0} students, afresh", [view.students.length])}</label>
			{#if who === 'all'}
				{#if led}<label class="flex items-center gap-2 ms-6"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={keep} />{tr("Leaders stay in their groups")}</label>{/if}
				<p class="m-0 ms-6 text-xs text-warning">{tr("The students in these groups now are mixed again. Marks and work stay with the group, so a student who moves gets the new group’s marks.")}</p>
			{/if}
			<label class="flex items-center gap-2"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={balance} />{tr("Spread genders evenly")}</label>
		</fieldset>
	{/if}
	<div class="flex gap-2">
		<button class="btn btn-primary btn-sm" disabled={busy || !ready} onclick={() => onshare({ set_id: setId, who, keep_leaders: who === 'all' && led && keep, balance })}>{tr("Share out over {0} groups", [groups.length])}</button>
		<button class="btn btn-ghost btn-sm" onclick={oncancel}>{tr("Cancel")}</button>
	</div>
</div>
