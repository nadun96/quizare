<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Which groups an activity uses (D-187, D-192): the course's general ones,
	// those of a purpose made before, or new ones made here. With a topic, its
	// own purposes come first, and (suggest) a new activity starts with one.
	import { api } from '$lib/api';
	import GroupSetForm from './GroupSetForm.svelte';
	import SetOptions from './SetOptions.svelte';
	import { suggested, type GroupSet } from './groupsets';

	let { classroomId, value = $bindable(null), name = '', small = false, topicId = null, suggest = false }: { classroomId: string; value?: string | null; name?: string; small?: boolean; topicId?: string | null; suggest?: boolean } = $props();
	let sets = $state<GroupSet[]>([]);
	let making = $state(false);
	let chosen = $state(false); // by the teacher: no more suggestions
	const course = $derived(classroomId);
	$effect(() => {
		api.get<{ sets: GroupSet[] }>(`/api/teacher/classrooms/${course}/group-sets`).then((r) => (sets = r.sets ?? []), () => {});
	});
	$effect(() => {
		if (suggest && !chosen && sets.length) value = suggested(sets, topicId);
	});
	function choose(v: string) {
		chosen = true;
		making = v === 'new';
		if (!making) value = v || null;
	}
</script>

<label class="vstack gap-1 small">{tr("Groups")}
	<select class="select w-auto max-w-full" class:select-sm={small} value={making ? 'new' : (value ?? '')} onchange={(e) => choose(e.currentTarget.value)}>
		<SetOptions {sets} {topicId} />
		<option value="new">{tr("New groups for this…")}</option>
	</select>
</label>
{#if making}
	<div class="w-full">
		<GroupSetForm {classroomId} {name} {sets} {topicId} onmade={(s) => { sets = [s, ...sets]; value = s.id; making = false; }} oncancel={() => (making = false)} />
	</div>
{/if}
