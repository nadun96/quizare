<script lang="ts">
	// A group's mark beside its name: its avatar on its colour (D-203), or a
	// plain dot of the colour when it has none. The name is always next to it,
	// so it is decorative to screen readers.
	let { color, figure = '', size = 26, dot = 11 }: { color: number; figure?: string; size?: number; dot?: number } = $props();
</script>

{#if figure}<span class="gb" style:--c="var(--cat-{color})" style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.58)}px" aria-hidden="true">{figure}</span>
{:else}<span class="gb-dot" style:background="var(--cat-{color})" style:width="{dot}px" style:height="{dot}px" aria-hidden="true"></span>{/if}

<style>
	.gb { display: inline-grid; place-items: center; flex: none; line-height: 1; vertical-align: middle; border-radius: 999px; border: 2px solid var(--c); background: color-mix(in oklab, var(--c) 18%, var(--color-base-100)); }
	.gb-dot { display: inline-block; flex: none; border-radius: 999px; vertical-align: middle; }
</style>
