<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Makes a purpose with its groups (D-187, D-192). Not a <form>: it also
	// sits inside an activity's own form.
	import { api, ApiError } from '$lib/api';
	import { emptySet, setBody, TIMES, type GroupSet, type SetForm } from './groupsets';

	let { classroomId, name = '', sets = [], topicId = null, copyOf, onmade, oncancel }: { classroomId: string; name?: string; sets?: Pick<GroupSet, 'id' | 'name'>[]; topicId?: string | null; copyOf?: string; onmade: (s: GroupSet) => void; oncancel: () => void } = $props();
	// svelte-ignore state_referenced_locally
	let f = $state<SetForm>({ ...emptySet(name), ...(copyOf === undefined ? {} : { forming: 'copy' as const, copy_of: copyOf }) });
	let errors = $state<Record<string, string>>({});
	// Joined or drawn: groups with a size, a time and a way to get leaders.
	const drawn = $derived(f.forming === 'join' || f.forming === 'random');
	let problem = $state('');
	let busy = $state(false);

	async function make() {
		busy = true;
		errors = {};
		problem = '';
		try {
			onmade(await api.post<GroupSet>(`/api/teacher/classrooms/${classroomId}/group-sets`, setBody(f, topicId ? [topicId] : [])));
		} catch (e) {
			errors = e instanceof ApiError ? (e.fields ?? {}) : {};
			if (!Object.keys(errors).length) problem = e instanceof ApiError ? e.message : tr("That didn’t work. Try again.");
		} finally {
			busy = false;
		}
	}
</script>

<div class="rounded-box border border-base-300 bg-base-100 p-4 vstack gap-3" role="group" aria-label={tr("New groups")}>
	<div class="flex flex-wrap items-end gap-3">
		<label class="vstack gap-1 small grow min-w-40">{tr("What are these groups for?")}<input class="input input-sm w-full" maxlength="50" placeholder={tr("e.g. Lab work")} bind:value={f.name} /></label>
		{#if f.forming !== 'copy'}<label class="vstack gap-1 small">{tr("Number of groups")}<input class="input input-sm w-24 tabular" type="number" min={f.forming === 'manual' ? 0 : 2} max="50" bind:value={f.count} /></label>{/if}
		{#if drawn}<label class="vstack gap-1 small">{tr("Most a group")}<input class="input input-sm w-28 tabular" type="number" min="1" max="1000" placeholder={tr("No limit")} bind:value={f.max_size} /></label>{/if}
	</div>
	<fieldset class="vstack gap-2 m-0 p-0 border-0">
		<legend class="small font-semibold">{tr("Who goes where")}</legend>
		<div class="flex flex-wrap items-center gap-2 small">
			<label class="flex items-center gap-2"><input type="radio" class="radio radio-sm" value="join" bind:group={f.forming} />{tr("Students join a group themselves")}</label>
			{#if f.forming === 'join'}<select class="select select-sm w-auto" bind:value={f.join_minutes} aria-label={tr("Time to join")}>
				{#each TIMES as t (t.v)}<option value={t.v}>{tr("for {0}", [tr(t.label)])}</option>{/each}
				<option value={0}>{tr("until I close it")}</option>
			</select>{/if}
		</div>
		<label class="flex items-center gap-2 small"><input type="radio" class="radio radio-sm" value="random" bind:group={f.forming} />{tr("Spread them at random now")}</label>
		<label class="flex items-center gap-2 small"><input type="radio" class="radio radio-sm" value="manual" bind:group={f.forming} />{tr("I put students in myself")}</label>
		<div class="flex flex-wrap items-center gap-2 small">
			<label class="flex items-center gap-2"><input type="radio" class="radio radio-sm" value="copy" bind:group={f.forming} />{tr("Copy groups made before, with their students")}</label>
			{#if f.forming === 'copy'}<select class="select select-sm w-auto max-w-full" bind:value={f.copy_of} aria-label={tr("Copy from")}>
				<option value="">{tr("General groups")}</option>
				{#each sets as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
			</select>{/if}
		</div>
		{#if drawn}<label class="flex items-center gap-2 small"><input type="checkbox" class="checkbox checkbox-sm" bind:checked={f.balance} />{tr("Spread genders evenly")}</label>{/if}
		{#if f.forming === 'copy'}<p class="m-0 text-xs muted">{tr("The copy is separate: changing it leaves the first ones as they are.")}</p>{/if}
		{#if f.forming === 'join'}<p class="m-0 text-xs muted">{tr("When the time is up, students with no group are spread at random.")}</p>{/if}
	</fieldset>
	{#if drawn}<fieldset class="vstack gap-2 m-0 p-0 border-0">
		<legend class="small font-semibold">{tr("Each group’s leader")}</legend>
		<div class="flex flex-wrap items-center gap-2">
			<select class="select select-sm w-auto max-w-full" bind:value={f.leaders} aria-label={tr("Each group’s leader")}>
				<option value="vote">{tr("The group votes")}</option>
				<option value="teacher">{tr("I choose")}</option>
				<option value="random">{tr("Chosen at random")}</option>
				<option value="none">{tr("No leader")}</option>
			</select>
			{#if f.leaders === 'vote' || f.leaders === 'teacher'}
				<select class="select select-sm w-auto" bind:value={f.lead_minutes} aria-label={tr("Time to choose a leader")}>
					{#each TIMES as t (t.v)}<option value={t.v}>{tr("within {0}", [tr(t.label)])}</option>{/each}
					{#if f.leaders === 'teacher'}<option value={0}>{tr("no time limit")}</option>{/if}
				</select>
			{/if}
		</div>
		{#if f.leaders === 'vote'}<p class="m-0 text-xs muted">{tr("The vote starts when joining ends. The most votes leads; a tie, or no votes, is settled at random. You can still choose a leader yourself.")}</p>
		{:else if f.leaders === 'teacher' && f.lead_minutes}<p class="m-0 text-xs muted">{tr("A group still without a leader when the time is up gets one at random.")}</p>{/if}
	</fieldset>{/if}
	{#each Object.values(errors) as e (e)}<p class="m-0 small text-error" role="alert">{e}</p>{/each}
	{#if problem}<p class="m-0 small text-error" role="alert">{problem}</p>{/if}
	<div class="flex gap-2">
		<button type="button" class="btn btn-primary btn-sm" disabled={busy || !f.name.trim() || (drawn && f.leaders === 'vote' && !f.lead_minutes)} onclick={make}>{tr("Make the groups")}</button>
		<button type="button" class="btn btn-ghost btn-sm" onclick={oncancel}>{tr("Cancel")}</button>
	</div>
</div>
