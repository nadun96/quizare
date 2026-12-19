<script lang="ts">
	// The switch between cards and a list (D-189). Put it in the list's toolbar
	// with the same name the list reads from `views`.
	import { tr } from '$lib/i18n/i18n.svelte';
	import Icon from './Icon.svelte';
	import { views, type View } from './views.svelte';

	let { name, usual = 'table' }: { name: string; usual?: View | 'table' } = $props();
	const now = $derived(views.of(name, usual));
</script>

<div class="join shrink-0" role="group" aria-label={tr("Show as")}>
	<button type="button" class="join-item btn btn-sm btn-square" class:btn-primary={now === 'cards'} aria-pressed={now === 'cards'} aria-label={tr("Cards")} title={tr("Cards")} onclick={() => views.set(name, 'cards')}><Icon name="grid" size={16} /></button>
	<button type="button" class="join-item btn btn-sm btn-square" class:btn-primary={now === 'list'} aria-pressed={now === 'list'} aria-label={tr("List")} title={tr("List")} onclick={() => views.set(name, 'list')}><Icon name="list" size={16} /></button>
</div>
