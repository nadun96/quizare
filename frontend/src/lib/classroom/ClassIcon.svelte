<script lang="ts">
	// A classroom's icon (D-167), or a book when it has none.
	import Icon from '../ui/Icon.svelte';

	let { id, icon = '', size = 32 }: { id: string; icon?: string; size?: number } = $props();
	let failed = $state(false);
	$effect(() => {
		void icon;
		failed = false;
	});
</script>

{#if icon && !failed}
	<img class="ci" src={`/api/classrooms/${id}/icon?v=${icon}`} alt="" width={size} height={size} style="width:{size}px;height:{size}px" onerror={() => (failed = true)} />
{:else}
	<span class="ci none" style="width:{size}px;height:{size}px" aria-hidden="true"><Icon name="book" size={Math.round(size * 0.5)} /></span>
{/if}

<style>
	.ci { flex: none; border-radius: 0.6rem; object-fit: cover; }
	.none { display: grid; place-items: center; color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 12%, var(--color-base-100)); }
</style>
