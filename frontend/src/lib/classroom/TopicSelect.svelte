<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Chooses one of a classroom's topics, by module (D-147). With no topics
	// there's nothing to choose, so it shows nothing.
	import { courseTopics, type TopicGroup } from './topics';

	let { classroomId, value = $bindable(null), compact = false }: { classroomId: string; value?: string | null; compact?: boolean } = $props();
	let groups = $state<TopicGroup[]>([]);

	async function load(id: string) {
		const found = await courseTopics(id);
		if (id !== classroomId) return; // another classroom was chosen meanwhile
		groups = found;
		// A topic chosen under another classroom doesn't carry over.
		if (value && !groups.some((g) => g.topics.some((t) => t.id === value))) value = null;
	}
	$effect(() => {
		groups = [];
		if (classroomId) load(classroomId).catch(() => {}); // the rest of the form still works
	});
</script>

{#if groups.length}
	<select class="select w-full max-w-xs" class:select-sm={compact} aria-label={tr("Topic")} value={value ?? ''} onchange={(e) => (value = e.currentTarget.value || null)}>
		<option value="">{tr("No topic")}</option>
		{#each groups as g (g.module.id)}
			<optgroup label={g.module.name}>
				{#each g.topics as t (t.id)}<option value={t.id} selected={t.id === value}>{t.name}</option>{/each}
			</optgroup>
		{/each}
	</select>
{/if}
