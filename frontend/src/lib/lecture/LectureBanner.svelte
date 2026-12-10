<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// A lecture's open polls and whiteboards (D-176), for students following
	// the presentation: checked every 10 seconds.
	import { api } from '../api';
	import Icon from '../ui/Icon.svelte';

	type Open = { title: string; join_code: string; board_open: boolean; groups: string };
	let { presentationId }: { presentationId: string } = $props();
	let open = $state<Open[]>([]);
	$effect(() => {
		const id = presentationId;
		const check = () => api.get<{ polls: Open[] }>(`/api/lecture-polls/${id}`).then((r) => (open = r.polls), () => {});
		check();
		const t = setInterval(check, 10000);
		return () => clearInterval(t);
	});
</script>

{#each open as p (p.join_code)}
	<div class="alert alert-info alert-soft py-2" role="status">
		<Icon name={p.board_open ? 'brush' : 'chart'} size={18} />
		<span class="grow">{p.groups !== 'off' ? tr("Group activity: {0}", [p.title]) : tr("Activity: {0}", [p.title])}</span>
		<a class="btn btn-sm btn-primary" href={'/p/' + p.join_code} target="_blank" rel="noopener">{tr("Join")}</a>
	</div>
{/each}
