<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Where someone is in the institution (D-171), on their account page.
	import { api } from '../api';
	import { placeLine, type Mine } from './org';

	let m = $state<Mine | null>(null);
	$effect(() => {
		api.get<Mine>('/api/my/org').then((r) => (m = r), () => {});
	});
</script>

{#if m && placeLine(m)}
	<p class="m-0 small"><span class="muted">{tr("Institution")}:</span> {placeLine(m)}</p>
{/if}
