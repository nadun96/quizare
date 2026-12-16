<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Editable list of choices (options, rows, columns, boxes, statements).
	import { flip } from 'svelte/animate';
	import Icon from '../ui/Icon.svelte';
	import IconBtn from '../ui/IconBtn.svelte';
	import { flipMs } from '../ui/motion';
	import { markFor } from './toon';
	import ToonMark from './ToonMark.svelte';
	import type { Choice } from './types';
	import MathText from '../richtext/MathText.svelte';
	import { textHasMath } from '../richtext/plain';

	let { items = $bindable([]), label, noun = 'option', min = 2, max = 50, letters = false, marks = false }: { items?: Choice[]; label: string; noun?: string; min?: number; max?: number; letters?: boolean; /** Each option's colour and shape, as people will see it (D-151). */ marks?: boolean } = $props();
	let keySeq = 0;
	const keys = new WeakMap<Choice, number>();
	const keyOf = (c: Choice) => {
		if (!keys.has(c)) keys.set(c, ++keySeq);
		return keys.get(c)!;
	};
	let inputs: HTMLInputElement[] = $state([]);

	// A new choice gets its id here, not when saved, so an answer key made
	// now still points at it after the list is reordered (D-178). Ids of
	// removed choices aren't used again.
	let last = 0;
	function add(after = items.length - 1) {
		const prefix = items.map((c) => c.id.match(/^([a-z]+)\d+$/)?.[1]).find(Boolean);
		last = Math.max(last, ...items.map((c) => Number(c.id.match(/\d+$/)?.[0] ?? 0))) + 1;
		items.splice(after + 1, 0, { id: prefix ? prefix + last : '', text: '' });
		queueMicrotask(() => inputs[after + 1]?.focus());
	}
	function move(i: number, d: number) {
		const j = i + d;
		if (j < 0 || j >= items.length) return;
		[items[i], items[j]] = [items[j], items[i]];
	}
</script>

<fieldset class="choice-list">
	<legend class="small font-semibold">{label}</legend>
	<ol class="vstack">
		{#each items as c, i (keyOf(c))}
			<li class="flex flex-wrap items-center gap-2" animate:flip={{ duration: flipMs() }}>
				{#if marks}<span class="toon-chip" aria-hidden="true" style:background={markFor(i).color}><ToonMark index={i} size={18} /></span>
				{:else}<span class="mark" aria-hidden="true">{letters ? String.fromCharCode(65 + i) : i + 1}</span>{/if}
				<input
					class="input input-sm option-input"
					bind:this={inputs[i]}
					bind:value={c.text}
					maxlength="300"
					aria-label="{noun} {i + 1}"
					placeholder="{noun[0].toUpperCase() + noun.slice(1)} {i + 1}"
					onkeydown={(e) => {
						if (e.key === 'Enter') {
							e.preventDefault();
							if (items.length < max) add(i);
						}
					}}
				/>
				{#if textHasMath(c.text)}<span class="pv small" style="order: 9"><MathText text={c.text} /></span>{/if}
				<IconBtn icon="arrow-up" label={tr("Up")} hint={tr("Move {0} {1} up", [noun, i + 1])} disabled={i === 0} onclick={() => move(i, -1)} />
				<IconBtn icon="arrow-down" label={tr("Down")} hint={tr("Move {0} {1} down", [noun, i + 1])} disabled={i === items.length - 1} onclick={() => move(i, 1)} />
				<IconBtn icon="x" label={tr("Remove")} hint={tr("Remove {0} {1}", [noun, i + 1])} size={15} disabled={items.length <= min} onclick={() => { last = Math.max(last, Number(c.id.match(/\d+$/)?.[0] ?? 0)); items.splice(i, 1); }} />
			</li>
		{/each}
	</ol>
	<button type="button" class="btn btn-sm mt-2" disabled={items.length >= max} onclick={() => add()}><Icon name="plus" size={14} />{tr("Add {0}", [noun])}</button>
</fieldset>

<style>
	.choice-list { border: 0; padding: 0; margin: 0; }
	.choice-list legend { padding: 0; margin-bottom: 0.4rem; }
	ol { list-style: none; padding: 0; margin: 0; }
	ol > li + li { margin-top: 0.4rem; }
	.mark { width: 1.6rem; text-align: center; font-size: 0.8rem; font-weight: 700; color: var(--color-muted); flex: none; }
	.toon-chip { display: grid; place-items: center; flex: none; width: 2rem; height: 2rem; border: 2.5px solid #1b2148; border-radius: 0.6rem; }
	/* Beside its mark and buttons, on one line unless it gets too narrow. */
	.option-input { flex: 1 1 10rem; min-width: 0; width: auto; }
	.pv { flex-basis: 100%; padding: 0.2rem 0.6rem; margin-left: 2rem; background: var(--color-base-200); border-left: 3px solid var(--color-primary); }
</style>
