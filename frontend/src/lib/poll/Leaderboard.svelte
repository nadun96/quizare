<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Live ranking (V2-02, D-42). Rows slide to their new place as scores
	// change; the viewer's own row is highlighted and, when they are outside
	// the top 10, pinned underneath.
	import { flip } from 'svelte/animate';
	import Icon from '../ui/Icon.svelte';
	import IconBtn from '../ui/IconBtn.svelte';
	import { flipMs, flyIn } from '../ui/motion';
	import { fmtPoints, ordinal } from './scoring';
	import type { Rank } from './types';

	let { ranks = [], me = null, meKey = '', teacher = false, big = false, limit = 10, unit = 'points', full = false, onrename }: {
		ranks?: Rank[];
		me?: Rank | null;
		meKey?: string;
		teacher?: boolean;
		big?: boolean;
		limit?: number;
		/** percent: scores are percentages (live session links). */
		unit?: 'points' | 'percent';
		/** Bars against 100 (percent), not against the leader. */
		full?: boolean;
		onrename?: (r: Rank) => void;
	} = $props();

	const shown = $derived(ranks.slice(0, limit));
	const meOutside = $derived(!!me && !shown.some((r) => r.key === me.key));
	const top = $derived(full ? 100 : Math.max(1, ...shown.map((r) => r.score)));
	const medal = (n: number) => (n <= 3 ? `m${n}` : '');
</script>

<div class="lb" class:big>
	{#if !shown.length}
		<p class="muted small m-0">{tr("Nobody has joined yet.")}</p>
	{:else}
		<ol class="rows" aria-label={tr("Leaderboard")}>
			{#each shown as r (r.key)}
				<li class="row" class:me={r.key === meKey} animate:flip={{ duration: flipMs() }} in:flyIn>
					<span class="pos tabular {medal(r.rank)}" aria-label={ordinal(r.rank)}>{r.rank}</span>
					<span class="who min-w-0">
						<span class="name truncate">{#if r.color}<span class="gdot" style:background="var(--cat-{r.color})" aria-hidden="true"></span>{/if}{#if r.figure}<span class="fig" aria-hidden="true">{r.figure}</span>{/if}{r.name}{#if r.key === meKey}<span class="badge badge-primary badge-xs ml-2">{tr("you")}</span>{/if}{#if r.move}<span class="move" class:up={r.move > 0} title={r.move > 0 ? tr("Up {0}", [r.move]) : tr("Down {0}", [-r.move])}><span aria-hidden="true">{r.move > 0 ? '▲' : '▼'}{Math.abs(r.move)}</span><span class="sr-only">{r.move > 0 ? tr("Up {0}", [r.move]) : tr("Down {0}", [-r.move])}</span></span>{/if}</span>
						{#if teacher && r.real_name && r.real_name !== r.name}<span class="small muted truncate block">{r.real_name}</span>{/if}
						<span class="track" aria-hidden="true"><span class="fill" style:width="{(r.score / top) * 100}%"></span></span>
					</span>
					<span class="pts tabular"><strong>{fmtPoints(r.score)}{unit === 'percent' ? '%' : ''}</strong><span class="small muted block">{r.detail ?? (r.members !== undefined ? `${r.members} ${r.members === 1 ? 'member' : 'members'}` : tr("{0} right", [r.correct]))}</span></span>
					{#if teacher && onrename}
						<IconBtn icon="pencil" label={tr("Rename")} hint={tr("Rename {0}", [r.name])} class="btn-ghost btn-xs" size={14} tip="left" onclick={() => onrename(r)} />
					{/if}
				</li>
			{/each}
		</ol>
		{#if meOutside && me}
			<p class="you-row small m-0"><Icon name="trophy" size={14} />{tr("You're")} <strong>{ordinal(me.rank)}</strong> {tr("with")} <strong class="tabular">{fmtPoints(me.score)}</strong> {tr("points")}</p>
		{/if}
		{#if ranks.length > limit}<p class="small muted m-0">{tr("and {0} more", [ranks.length - limit])}</p>{/if}
	{/if}
</div>

<style>
	.lb { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.5rem; }
	.rows { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.35rem; }
	.row { display: grid; grid-template-columns: 2rem minmax(0, 1fr) auto auto; gap: 0.75rem; align-items: center; padding: 0.5rem 0.75rem; border-radius: var(--radius-box); background: var(--color-base-100); border: 1px solid var(--color-base-300); }
	.row.me { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 8%, var(--color-base-100)); }
	.pos { width: 2rem; height: 2rem; border-radius: 999px; display: grid; place-items: center; font-weight: 750; background: var(--color-base-200); }
	/* Medals carry the rank number too, so colour is never the only cue. */
	.pos.m1 { background: #f5c542; color: #3d2f00; }
	.pos.m2 { background: #c9d1db; color: #1f2833; }
	.pos.m3 { background: #d99a6c; color: #331a07; }
	.name { display: block; font-weight: 600; }
	.fig { margin-right: 0.4rem; }
	.gdot { display: inline-block; width: 0.7rem; height: 0.7rem; border-radius: 999px; margin-right: 0.45rem; vertical-align: 0.05em; box-shadow: 0 0 0 1.5px var(--color-base-100), 0 0 0 2.5px color-mix(in oklab, var(--color-base-content) 25%, transparent); }
	.move { margin-left: 0.5rem; font-size: 0.75em; font-weight: 700; color: var(--color-error); }
	.move.up { color: var(--color-success); }
	.track { display: block; height: 0.3rem; margin-top: 0.3rem; border-radius: 999px; background: var(--color-base-200); overflow: hidden; }
	.fill { display: block; height: 100%; border-radius: inherit; background: var(--color-primary); transition: width 600ms var(--ease-out); }
	.pts { text-align: right; line-height: 1.15; }
	.you-row { display: flex; gap: 0.4rem; align-items: center; padding: 0.5rem 0.75rem; border-radius: var(--radius-box); border: 1px dashed var(--color-primary); }
	.big .row { padding: 0.75rem 1.25rem; font-size: 1.35rem; grid-template-columns: 3rem minmax(0, 1fr) auto auto; }
	.big .pos { width: 2.75rem; height: 2.75rem; font-size: 1.25rem; }
	.big .track { height: 0.5rem; }
	@media (prefers-reduced-motion: reduce) { .fill { transition: none; } }
</style>
