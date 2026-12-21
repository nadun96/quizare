<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The panel where a group's teacher or leader picks its avatar (D-203).
	import { onMount } from 'svelte';
	import { loadPersona, persona } from '../account/persona.svelte';
	import FigurePicker from '../ui/FigurePicker.svelte';
	import GroupBadge from './GroupBadge.svelte';

	let { group, busy = false, onpick }: { group: { name: string; color: number; figure: string }; busy?: boolean; onpick: (figure: string) => void } = $props();
	let failed = $state(false);
	onMount(() => {
		if (!persona.v) loadPersona().catch(() => (failed = true));
	});
</script>

{#if persona.v}
	<FigurePicker figures={persona.v.figures} value={group.figure} label={tr("Avatar of {0}", [group.name])} noneLabel={tr("No avatar")} {busy} {onpick}>
		{#snippet none()}<GroupBadge color={group.color} dot={18} />{/snippet}
	</FigurePicker>
{:else if failed}<p class="m-0 small text-error">{tr("Could not load the avatars. Try again.")}</p>
{:else}<span class="loading loading-dots loading-sm"></span>{/if}
