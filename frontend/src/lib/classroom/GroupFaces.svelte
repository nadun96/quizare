<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A group's members as students see them: the avatar each picked (D-201)
	// and their name, the leader marked with a star.
	import Avatar from '../ui/Avatar.svelte';
	import type { GroupPerson } from './groups';

	let { members }: { members: GroupPerson[] } = $props();
</script>

<ul class="m-0 p-0 list-none flex flex-wrap gap-x-3 gap-y-1.5 small" aria-label={tr("Members")}>
	{#each members as m (m.user_id)}
		<li class="flex items-center gap-1.5 min-w-0"><Avatar id={m.user_id} name={m.name} avatar={m.avatar} size={24} /><span class="min-w-0 break-words">{m.name}{#if m.role === 'leader'}{' '}<span title={tr("Leader")} aria-hidden="true">★</span><span class="sr-only">({tr("Leader")})</span>{/if}</span></li>
	{/each}
</ul>
