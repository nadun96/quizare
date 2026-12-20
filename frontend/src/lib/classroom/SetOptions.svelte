<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The groups an activity can use, as a <select>'s options (D-192): those
	// attached to its topic, the general ones, then the other purposes.
	import { forTopic, type GroupSet } from './groupsets';

	let { sets, topicId = null }: { sets: GroupSet[]; topicId?: string | null } = $props();
	const split = $derived(forTopic(sets, topicId));
</script>

{#if split.here.length}
	<optgroup label={tr("For this topic")}>{#each split.here as s (s.id)}<option value={s.id}>{s.name} ({s.groups})</option>{/each}</optgroup>
{/if}
<option value="">{tr("General groups")}</option>
{#if split.others.length}
	<optgroup label={tr("Made for other purposes")}>{#each split.others as s (s.id)}<option value={s.id}>{s.name} ({s.groups})</option>{/each}</optgroup>
{/if}
