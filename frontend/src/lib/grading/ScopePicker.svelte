<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// "Report for": the whole classroom, a module, a topic, or one quiz or
	// tutorial (D-130). A course collects many, so it can be searched (D-193).
	import SearchSelect from '../ui/SearchSelect.svelte';
	import type { ScopeOption } from './grading';

	let { options, value, onchange }: { options: ScopeOption[]; value: string; onchange: (v: string) => void } = $props();
</script>

<div class="relative flex min-w-0 max-w-full items-center gap-2 small">
	<span class="muted whitespace-nowrap">{tr("Report for")}</span>
	<SearchSelect {options} {value} {onchange} label={tr("Report for")} marked={value !== 'all'} />
</div>
