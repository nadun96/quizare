<script lang="ts">
	import type { Snippet } from 'svelte';
	// Picks an avatar from the platform's list (D-201), for a person or a
	// group (D-203). "none" draws the choice of having no avatar.
	let { figures, value, label, noneLabel, busy = false, onpick, none }: { figures: string[]; value: string; label: string; noneLabel: string; busy?: boolean; onpick: (figure: string) => void; none: Snippet } = $props();
</script>

<div class="flex flex-wrap gap-1.5" role="radiogroup" aria-label={label}>
	<button type="button" role="radio" aria-checked={!value} class="fig" class:on={!value} disabled={busy} onclick={() => onpick('')} title={noneLabel} aria-label={noneLabel}>{@render none()}</button>
	{#each figures as f (f)}
		<button type="button" role="radio" aria-checked={value === f} class="fig" class:on={value === f} disabled={busy} onclick={() => onpick(f)} aria-label={f}><span aria-hidden="true">{f}</span></button>
	{/each}
</div>

<style>
	.fig { width: 2.75rem; height: 2.75rem; display: grid; place-items: center; font-size: 1.5rem; line-height: 1; border: 2px solid transparent; border-radius: 999px; background: var(--color-base-200); cursor: pointer; }
	.fig:hover { border-color: var(--color-base-300); }
	.fig.on { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 12%, var(--color-base-100)); }
	.fig:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
</style>
