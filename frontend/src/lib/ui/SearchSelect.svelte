<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A <select> for long lists (D-193): opens with a search box, narrows as
	// you type, groups its options. Arrow keys and Enter choose, Esc closes.
	import { tick } from 'svelte';
	import Icon from './Icon.svelte';
	import { matching, type SearchOption } from './searchselect';

	let { options, value, label, onchange, marked = false }: { options: SearchOption[]; value: string; label: string; onchange: (v: string) => void; marked?: boolean } = $props();
	const uid = $props.id();
	let open = $state(false);
	let q = $state('');
	let at = $state(0);
	let root = $state<HTMLElement>();
	let box = $state<HTMLInputElement>();
	let button = $state<HTMLButtonElement>();
	let list = $state<HTMLElement>();

	const shown = $derived(matching(options, q));
	const current = $derived(options.find((o) => o.value === value));

	async function show() {
		open = true;
		q = '';
		at = Math.max(0, options.findIndex((o) => o.value === value));
		await tick();
		box?.focus();
		reveal();
	}
	function hide(back = true) {
		open = false;
		if (back) button?.focus();
	}
	function choose(o?: SearchOption) {
		if (!o) return;
		hide();
		if (o.value !== value) onchange(o.value);
	}
	const reveal = () => list?.querySelector('[data-at="true"]')?.scrollIntoView?.({ block: 'nearest' });
	async function key(e: KeyboardEvent) {
		const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (step) {
			e.preventDefault();
			if (shown.length) at = (at + step + shown.length) % shown.length;
			await tick();
			reveal();
		} else if (e.key === 'Enter') {
			e.preventDefault();
			choose(shown[at]);
		} else if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			hide();
		}
	}
	// Closes when the focus, or a press, goes elsewhere.
	function away(e: Event) {
		if (open && root && !root.contains(e.target as Node)) hide(false);
	}
</script>

<svelte:document onpointerdown={away} onfocusin={away} />

<div class="relative min-w-0" bind:this={root}>
	<button type="button" class="select select-sm w-auto max-w-full sm:max-w-96" class:select-primary={marked} bind:this={button} aria-haspopup="listbox" aria-expanded={open} aria-label={`${label}: ${current ? tr(current.label) : ''}`} onclick={() => (open ? hide() : show())}>
		<span class="truncate">{current ? tr(current.label) : tr("Choose…")}</span>
	</button>
	{#if open}
		<div class="panel rounded-box border border-base-300 bg-base-100 shadow-lg p-2 vstack gap-2">
			<label class="input input-sm w-full"><Icon name="search" size={14} /><input type="text" role="combobox" autocomplete="off" aria-expanded="true" aria-controls="{uid}-list" aria-activedescendant={shown[at] ? `${uid}-${at}` : undefined} aria-label={tr("Search")} placeholder={tr("Search")} bind:this={box} bind:value={q} oninput={() => (at = 0)} onkeydown={key} /></label>
			<div class="list" id="{uid}-list" role="listbox" aria-label={label} bind:this={list}>
				{#each shown as o, i (o.value)}
					{#if o.group && o.group !== shown[i - 1]?.group}<p class="m-0 px-2 pt-2 pb-1 text-xs font-semibold muted" aria-hidden="true">{tr(o.group)}</p>{/if}
					<!-- The search box keeps the focus and handles the keys. -->
					<!-- svelte-ignore a11y_click_events_have_key_events -->
					<div class="option small" class:at={i === at} data-at={i === at} id="{uid}-{i}" role="option" tabindex="-1" aria-selected={o.value === value} onclick={() => choose(o)} onpointermove={() => (at = i)}>
						<span class="check">{#if o.value === value}<Icon name="check" size={14} />{/if}</span><span class="min-w-0 break-words">{tr(o.label)}</span>
					</div>
				{:else}<p class="m-0 p-2 small muted">{tr("Nothing matches.")}</p>{/each}
			</div>
		</div>
	{/if}
</div>

<style>
	.panel { position: absolute; z-index: 30; top: calc(100% + 0.25rem); inset-inline-start: 0; width: min(26rem, calc(100vw - 3rem)); }
	.list { max-height: min(22rem, 50vh); overflow-y: auto; }
	.option { display: flex; align-items: flex-start; gap: 0.4rem; padding: 0.45rem 0.5rem; border-radius: var(--radius-field); cursor: pointer; }
	.option.at { background: var(--color-base-200); }
	.option[aria-selected='true'] { font-weight: 600; }
	.check { width: 0.9rem; flex: none; padding-top: 0.15rem; }
	@media (max-width: 639px) {
		/* Under the whole row (the nearest positioned parent), as wide as the page. */
		.relative { position: static; }
		.panel { width: calc(100vw - 2rem); }
	}
</style>
