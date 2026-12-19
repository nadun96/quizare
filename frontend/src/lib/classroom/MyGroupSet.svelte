<script lang="ts">
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A student's side of groups made for an assessment (D-187): joining one,
	// then voting for its leader.
	import { api } from '$lib/api';
	import type { MyGroup } from './groups';
	import type { MySet } from './groupsets';

	let { set, groups, busy, run }: { set: MySet; groups: MyGroup[]; busy: string; run: (id: string, act: () => Promise<unknown>, done: string) => void } = $props();
	const mine = $derived(groups.find((g) => g.mine));
	const when = (s: string) => new Date(s).toLocaleString(localeTag(), { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
	const voting = $derived(set.phase === 'leader' && set.leaders === 'vote' && !!mine);
	let choice = $state('');
	$effect(() => {
		choice = set.vote ?? '';
	});
	const join = (g: MyGroup) => run(g.id, () => api.post(`/api/my/groups/${g.id}`), tr("You joined {0}", [g.name]));
	const leave = (g: MyGroup) => run(g.id, () => api.del(`/api/my/groups/${g.id}`), tr("You left {0}", [g.name]));
	const vote = () => run(mine!.id, () => api.post(`/api/my/groups/${mine!.id}/vote`, { user_id: choice }), tr("Your vote is in"));
</script>

{#if set.phase === 'joining'}
	<div class="card card-border bg-base-100 p-4 vstack gap-2">
		<h3 class="m-0 text-base">{tr("{0}: choose your group", [set.name])}</h3>
		<p class="m-0 small muted">{#if set.join_until}{tr("Until {0}. After that, anyone without a group is put in one at random.", [when(set.join_until)])}{:else}{tr("Until your teacher closes it. After that, anyone without a group is put in one at random.")}{/if}</p>
		<ul class="m-0 p-0 list-none rows">
			{#each groups as g (g.id)}
				<li class:on={g.mine}>
					<span class="dot" style:background="var(--cat-{g.color})" aria-hidden="true"></span>
					<span class="min-w-0 grow break-words">{g.name} <span class="text-xs muted tabular">{g.size}{#if set.max_size}/{set.max_size}{/if}</span></span>
					{#if g.mine}<span class="badge badge-success badge-soft badge-sm">{tr("Yours")}</span><button class="btn btn-ghost btn-xs" disabled={busy === g.id} onclick={() => leave(g)}>{tr("Leave")}</button>
					{:else if g.full}<span class="small muted">{tr("Full")}</span>
					{:else}<button class="btn btn-sm" disabled={busy === g.id} onclick={() => join(g)}>{mine ? tr("Move here") : tr("Join")}</button>{/if}
				</li>
			{/each}
		</ul>
	</div>
{:else if voting && mine}
	<div class="card card-border bg-base-100 p-4 vstack gap-2">
		<h3 class="m-0 text-base">{tr("{0}: vote for your leader", [mine.name])}</h3>
		<p class="m-0 small muted">{#if set.lead_until}{tr("Until {0}.", [when(set.lead_until)])}{' '}{/if}{tr("Only the result is shown, not who voted for whom. You can change your vote until then.")}</p>
		<div class="vstack gap-1" role="radiogroup" aria-label={tr("Leader of {0}", [mine.name])}>
			{#each mine.members ?? [] as m (m.user_id)}
				<label class="flex items-center gap-2"><input type="radio" class="radio radio-sm" name={'lead-' + set.id} value={m.user_id} bind:group={choice} /><span class="min-w-0 break-words">{m.name}</span></label>
			{/each}
		</div>
		<div class="flex items-center gap-2"><button class="btn btn-primary btn-sm" disabled={!choice || choice === set.vote || busy === mine.id} onclick={vote}>{set.vote ? tr("Change my vote") : tr("Vote")}</button>{#if set.vote}<span class="small muted">{tr("You’ve voted.")}</span>{/if}</div>
	</div>
{/if}

<style>
	.dot { width: 0.7rem; height: 0.7rem; border-radius: 999px; flex: none; }
	.rows li { display: flex; align-items: center; gap: 0.6rem; padding: 0.45rem 0.6rem; border-radius: var(--radius-field); }
	.rows li.on { background: color-mix(in oklab, var(--color-success) 10%, transparent); }
</style>
