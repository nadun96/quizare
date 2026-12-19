<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Which groups an assessment uses (D-187): the course's own, a set made
	// before, or new ones made here.
	import { api } from '$lib/api';
	import GroupSetForm from './GroupSetForm.svelte';
	import type { GroupSet } from './groupsets';

	let { classroomId, value = $bindable(null), name = '', small = false }: { classroomId: string; value?: string | null; name?: string; small?: boolean } = $props();
	let sets = $state<GroupSet[]>([]);
	let making = $state(false);
	$effect(() => {
		api.get<{ sets: GroupSet[] }>(`/api/teacher/classrooms/${classroomId}/group-sets`).then((r) => (sets = r.sets ?? []), () => {});
	});
	function choose(v: string) {
		making = v === 'new';
		if (!making) value = v || null;
	}
</script>

<label class="vstack gap-1 small">{tr("Groups")}
	<select class="select w-auto max-w-full" class:select-sm={small} value={making ? 'new' : (value ?? '')} onchange={(e) => choose(e.currentTarget.value)}>
		<option value="">{tr("The course’s groups")}</option>
		{#each sets as s (s.id)}<option value={s.id}>{s.name} ({s.groups})</option>{/each}
		<option value="new">{tr("New groups for this…")}</option>
	</select>
</label>
{#if making}
	<div class="w-full">
		<GroupSetForm {classroomId} {name} onmade={(s) => { sets = [s, ...sets]; value = s.id; making = false; }} oncancel={() => (making = false)} />
	</div>
{/if}
