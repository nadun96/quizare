<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The slide on a meeting's or tutoring session's screen (D-170), with the
	// controls for whoever may turn it: the teacher always, a student while
	// presenting.
	import { api, ApiError } from '../api';
	import StageCard from '../classpres/StageCard.svelte';
	import { toast } from '../ui/toast.svelte';
	import { asStage, canTurn, roomPath, slideUrl, type RoomKind, type Screen } from './deck.svelte';

	let { kind, roomId, screen, control = false, onchange }: { kind: RoomKind; roomId: string; screen: Screen; control?: boolean; onchange?: (s: Screen | null) => void } = $props();
	let busy = $state(false);

	async function run(f: () => Promise<{ screen: Screen | null } | void>) {
		busy = true;
		try {
			const r = await f();
			onchange?.(r ? r.screen : null);
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work. Try again."), 'error');
		} finally {
			busy = false;
		}
	}
	const turn = (n: number) => {
		onchange?.({ ...screen, slide: n }); // straight away; the next check agrees
		run(() => api.put<{ screen: Screen | null }>(roomPath(kind, roomId) + '/screen/slide', { n }));
	};
	const takeOver = () => run(() => api.put<{ screen: Screen | null }>(roomPath(kind, roomId) + '/screen', { deck_id: screen.deck_id }));
	const stop = () => run(() => api.del<void>(roomPath(kind, roomId) + '/screen'));
</script>

<StageCard stage={asStage(screen)} src={slideUrl(screen.deck_id, screen.slide)} canTurn={canTurn(screen, control)} {busy} onturn={turn}>
	{#snippet actions()}
		{#if control}
			<span class="small muted grow">{screen.presenter_name ? tr("{0} turns the slides; you can too.", [screen.presenter_name]) : tr("You turn the slides.")}</span>
			{#if screen.presenter_name}<button class="btn btn-sm" disabled={busy} onclick={takeOver}>{tr("Take over")}</button>{/if}
			<button class="btn btn-sm btn-error btn-outline" disabled={busy} onclick={stop}>{tr("Stop presenting")}</button>
		{:else if screen.presenting}
			<button class="btn btn-sm btn-error btn-outline" disabled={busy} onclick={stop}>{tr("End presenting")}</button>
		{/if}
	{/snippet}
</StageCard>
