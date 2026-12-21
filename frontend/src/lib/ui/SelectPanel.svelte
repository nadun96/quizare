<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The list a <select> opens (D-196): see selectsearch.ts.
	import { onMount, tick } from 'svelte';
	import Icon from './Icon.svelte';
	import { matching } from './searchselect';
	import type { PanelOption } from './selectsearch';

	let { select, options, value, label, typed = '', touch = false, onchoose, onclose }: { select: HTMLSelectElement; options: PanelOption[]; value: string; label: string; typed?: string; touch?: boolean; onchoose: (index: number) => void; onclose: (back?: boolean) => void } = $props();
	const uid = $props.id();
	let root = $state<HTMLElement>();
	let box = $state<HTMLInputElement>();
	let list = $state<HTMLElement>();
	// svelte-ignore state_referenced_locally
	let q = $state(typed);
	const shown = $derived(matching(options, q));
	const usable = (i: number) => shown[i] && !shown[i].disabled;
	// svelte-ignore state_referenced_locally
	let at = $state(typed ? Math.max(0, matching(options, typed).findIndex((o) => !o.disabled)) : Math.max(0, options.findIndex((o) => o.value === value)));
	let place = $state('');

	// Under the field, or above it when there's more room there; it follows
	// the field when the page scrolls.
	function position() {
		const r = select.getBoundingClientRect();
		const [w, h] = [document.documentElement.clientWidth, window.visualViewport?.height ?? window.innerHeight];
		const width = Math.min(Math.max(r.width, 240), w - 16);
		const [below, above] = [h - r.bottom - 12, r.top - 12];
		const up = below < 260 && above > below;
		const left = Math.max(8, Math.min(r.left, w - width - 8));
		place = `left:${left}px;min-width:${width}px;max-width:${Math.min(Math.max(width, 448), w - left - 8)}px;max-height:${Math.max(160, Math.min(up ? above : below, 420))}px;` + (up ? `bottom:${window.innerHeight - r.top + 4}px` : `top:${r.bottom + 4}px`);
	}
	const reveal = () => list?.querySelector('[data-at="true"]')?.scrollIntoView?.({ block: 'nearest' });
	onMount(() => {
		position();
		root?.showPopover?.(); // above everything, dialogs and full screen included
		// On a phone the keyboard would cover the list: it waits for a tap on the search.
		(touch ? root : box)?.focus({ preventScroll: true });
		tick().then(reveal);
	});

	async function step(n: number) {
		if (!shown.some((o) => !o.disabled)) return;
		let i = at;
		do i = (i + n + shown.length) % shown.length;
		while (!usable(i));
		at = i;
		await tick();
		reveal();
	}
	function key(e: KeyboardEvent) {
		// The page's own shortcuts mustn't act on what is typed here.
		e.stopPropagation();
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') (e.preventDefault(), step(e.key === 'ArrowDown' ? 1 : -1));
		else if (e.key === 'Enter') (e.preventDefault(), usable(at) && onchoose(Number(shown[at].value)));
		else if (e.key === 'Escape') (e.preventDefault(), onclose());
		else if (e.key === 'Tab') (e.preventDefault(), onclose());
	}
	function away(e: Event) {
		const t = e.target as Node;
		if (!root?.contains(t) && !select.contains(t)) onclose(false);
	}
</script>

<svelte:window onresize={position} onscrollcapture={(e) => !root?.contains(e.target as Node) && position()} />
<svelte:document onpointerdown={away} onfocusin={away} />

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="select-panel" popover="manual" style={place} bind:this={root} tabindex="-1" role="dialog" aria-label={label || tr("Choose")} onkeydown={key}>
	<label class="input input-sm w-full shrink-0"><Icon name="search" size={14} /><input type="text" role="combobox" autocomplete="off" aria-expanded="true" aria-controls="{uid}-list" aria-activedescendant={shown[at] ? `${uid}-${at}` : undefined} aria-label={tr("Search")} placeholder={tr("Search")} bind:this={box} bind:value={q} oninput={() => (at = Math.max(0, shown.findIndex((o) => !o.disabled)))} /></label>
	<div class="list" id="{uid}-list" role="listbox" aria-label={label} bind:this={list}>
		{#each shown as o, i (o.value)}
			{#if o.group && o.group !== shown[i - 1]?.group}<p class="m-0 px-2 pt-2 pb-1 text-xs font-semibold muted" aria-hidden="true">{o.group}</p>{/if}
			<!-- The search box keeps the focus and handles the keys. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<div class="option" class:at={i === at} class:off={o.disabled} data-at={i === at} id="{uid}-{i}" role="option" tabindex="-1" aria-selected={o.value === value} aria-disabled={o.disabled || undefined} onclick={() => !o.disabled && onchoose(Number(o.value))} onpointermove={() => !o.disabled && (at = i)}>
				<span class="check">{#if o.value === value}<Icon name="check" size={14} />{/if}</span><span class="min-w-0 break-words">{o.label || '–'}</span>
			</div>
		{:else}<p class="m-0 p-2 small muted" role="status">{tr("Nothing matches.")}</p>{/each}
	</div>
</div>

<style>
	.select-panel { position: fixed; inset: auto; margin: 0; z-index: 70; width: max-content; box-sizing: border-box; overflow: hidden; flex-direction: column; gap: 0.5rem; padding: 0.5rem; font-size: 0.95rem; font-weight: 400; text-align: start; color: var(--color-base-content); background: var(--color-base-100); border: 1px solid var(--color-base-300); border-radius: var(--radius-box); box-shadow: 0 8px 24px rgb(0 0 0 / 0.18); }
	.select-panel:popover-open { display: flex; }
	.select-panel:focus { outline: none; }
	:global(html.toon) .select-panel { border: 2px solid var(--toon-ink); border-radius: 1rem; }
	.list { min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
	.option { display: flex; align-items: flex-start; gap: 0.4rem; padding: 0.5rem; border-radius: var(--radius-field); cursor: pointer; }
	.option.at { background: var(--color-base-200); }
	.option.off { opacity: 0.5; cursor: default; }
	.option[aria-selected='true'] { font-weight: 600; }
	.check { width: 0.9rem; flex: none; padding-top: 0.2rem; }
	@media (pointer: coarse) { .option { padding-block: 0.7rem; } }
</style>
