<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A page's own tabs under the main navigation (D-197). The one open is in
	// the address, so Back, a reload and a shared link return to it.
	import { page } from '$app/state';
	import { urlState } from '../urlstate';
	import { tabFrom, tabKey } from './tabs';

	let { tabs, value = $bindable(), label }: { tabs: { v: string; label: string; count?: number }[]; value: string; label: string } = $props();
	let bar = $state<HTMLElement>();

	$effect(() => {
		void page.url; // the page's own link goes back to its first tab
		value = tabFrom(urlState.read().get('tab'), tabs);
	});
	function open(v: string) {
		value = v;
		const p = urlState.read();
		if (v === tabs[0].v) p.delete('tab');
		else p.set('tab', v);
		urlState.write(p);
	}
	function key(e: KeyboardEvent, i: number) {
		const n = tabKey(e.key, i, tabs.length);
		if (n === null) return;
		e.preventDefault();
		open(tabs[n].v);
		(bar?.children[n] as HTMLElement | undefined)?.focus();
	}
</script>

<div class="tabs tabs-border tabs-scroll page-tabs" role="tablist" aria-label={label} bind:this={bar}>
	{#each tabs as t, i (t.v)}
		<button class="tab" role="tab" aria-selected={value === t.v} tabindex={value === t.v ? 0 : -1} class:tab-active={value === t.v} onclick={() => open(t.v)} onkeydown={(e) => key(e, i)}>{tr(t.label)}{#if t.count}<span class="badge badge-sm badge-soft ms-2">{t.count}</span>{/if}</button>
	{/each}
</div>

<style>
	.page-tabs { margin-bottom: 0; }
</style>
