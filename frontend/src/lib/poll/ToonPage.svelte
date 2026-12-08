<script lang="ts">
	// A teacher's poll page in the poll's look: cartoon (D-151) or classic (D-169).
	import type { Snippet } from 'svelte';
	import '@fontsource-variable/fredoka';
	import './toon.css';
	import { lookAttrs, type Look } from '../look.svelte';

	let { children, look = 'cartoon' }: { children: Snippet; look?: Look } = $props();
	const a = $derived(lookAttrs(look));
</script>

<div class="toon toon-page" class:classic={!a.cartoon} data-theme={a.theme} style={a.style}>
	{@render children()}
</div>

<style>
	.toon-page { min-height: calc(100dvh - 4rem); }
</style>
