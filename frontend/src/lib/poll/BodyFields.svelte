<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// The options and limits of a question, per type (D-40): the form polls and
	// quizzes share (D-181).
	import ChoiceList from './ChoiceList.svelte';
	import type { PollBody, PollType } from './types';

	let { type, body = $bindable() }: { type: PollType; body: PollBody } = $props();

	const LIKERT_PRESETS: Record<string, string[]> = {
		'Agreement (5)': ['Strongly disagree', 'Disagree', 'Neutral', 'Agree', 'Strongly agree'],
		'Agreement (7)': ['Strongly disagree', 'Disagree', 'Somewhat disagree', 'Neutral', 'Somewhat agree', 'Agree', 'Strongly agree'],
		'Satisfaction (5)': ['Very dissatisfied', 'Dissatisfied', 'Neutral', 'Satisfied', 'Very satisfied'],
		'Frequency (5)': ['Never', 'Rarely', 'Sometimes', 'Often', 'Always'],
		'Difficulty (5)': ['Very easy', 'Easy', 'OK', 'Hard', 'Very hard']
	};
	const num = (v: string) => (v === '' ? undefined : Number(v));
</script>

{#if type === 'SINGLE' || type === 'MULTI' || type === 'BLANK_OPT'}
	<ChoiceList marks={type === 'SINGLE' || type === 'MULTI'} bind:items={body.options} label={type === 'BLANK_OPT' ? tr("Word choices (shared by all blanks)") : tr("Options")} letters={type !== 'BLANK_OPT'} />
	{#if type === 'SINGLE'}
		<div class="join">
			<button type="button" class="btn btn-sm join-item" class:btn-primary={body.display !== 'dropdown'} onclick={() => (body.display = 'radio')}>{tr("Radio buttons")}</button>
			<button type="button" class="btn btn-sm join-item" class:btn-primary={body.display === 'dropdown'} onclick={() => (body.display = 'dropdown')}>{tr("Dropdown")}</button>
		</div>
	{/if}
	{#if type === 'MULTI'}
		<div class="max-w-xs"><label for="pq-max">{tr("Most choices allowed (0 = any)")}</label><input id="pq-max" class="input input-sm w-full" type="number" min="0" max={body.options?.length ?? 0} bind:value={body.max_choices} /></div>
	{/if}
{:else if type === 'MATCH'}
	<div class="grid gap-4 sm:grid-cols-2">
		<ChoiceList bind:items={body.left} label={tr("Left items")} noun="item" />
		<ChoiceList bind:items={body.right} label={tr("Right items")} noun="item" />
	</div>
{:else if type === 'DRAG'}
	<div class="join">
		<button type="button" class="btn btn-sm join-item" class:btn-primary={!body.zones} onclick={() => (body.zones = undefined)}>{tr("Rank in order")}</button>
		<button type="button" class="btn btn-sm join-item" class:btn-primary={!!body.zones} onclick={() => (body.zones = body.zones ?? [{ id: 'z1', text: 'Box 1' }, { id: 'z2', text: 'Box 2' }])}>{tr("Sort into boxes")}</button>
	</div>
	<ChoiceList bind:items={body.options} label={tr("Items")} noun="item" />
	{#if body.zones}<ChoiceList bind:items={body.zones} label={tr("Boxes")} noun="box" max={10} />{/if}
{:else if type === 'LIKERT'}
	<ChoiceList bind:items={body.rows} label={tr("Statements")} noun="statement" min={1} max={20} />
	<div>
		<p class="small font-semibold m-0 mb-1">{tr("Scale")}</p>
		<div class="flex flex-wrap gap-1">
			{#each Object.entries(LIKERT_PRESETS) as [name, labels] (name)}
				<button type="button" class="btn btn-xs" class:btn-primary={JSON.stringify(body.scale) === JSON.stringify(labels)} onclick={() => (body.scale = [...labels])}>{name}</button>
			{/each}
		</div>
		<div class="mt-2 grid gap-1 sm:grid-cols-2">
			{#each body.scale ?? [] as _, i (i)}<input class="input input-sm w-full" bind:value={body.scale![i]} aria-label={tr("Scale point {0}", [i + 1])} maxlength="40" />{/each}
		</div>
	</div>
{:else if type === 'MATRIX'}
	<div class="join">
		{#each [['single', 'One per row'], ['multi', 'Several per row'], ['text', 'Text boxes']] as [m, l] (m)}
			<button type="button" class="btn btn-sm join-item" class:btn-primary={body.mode === m} onclick={() => (body.mode = m as PollBody['mode'])}>{l}</button>
		{/each}
	</div>
	<div class="grid gap-4 sm:grid-cols-2">
		<ChoiceList bind:items={body.rows} label={tr("Rows")} noun="row" min={1} max={20} />
		<ChoiceList bind:items={body.columns} label={tr("Columns")} noun="column" max={10} />
	</div>
{:else if type === 'RATING'}
	<div class="max-w-xs"><label for="pq-pts">{tr("Stars")}</label>
		<select id="pq-pts" class="select select-sm w-full" bind:value={body.points}>{#each [3, 4, 5, 6, 7, 8, 9, 10] as n (n)}<option value={n}>{n}</option>{/each}</select></div>
{:else if type === 'SLIDER' || type === 'NUMBER'}
	<div class="grid grid-cols-3 gap-2">
		<div><label for="pq-min">{tr("Minimum")}</label><input id="pq-min" class="input input-sm w-full" type="number" value={body.min ?? ''} oninput={(e) => (body.min = num(e.currentTarget.value))} placeholder={type === 'NUMBER' ? 'none' : ''} /></div>
		<div><label for="pq-maxv">{tr("Maximum")}</label><input id="pq-maxv" class="input input-sm w-full" type="number" value={body.max ?? ''} oninput={(e) => (body.max = num(e.currentTarget.value))} placeholder={type === 'NUMBER' ? 'none' : ''} /></div>
		<div><label for="pq-step">{tr("Step")}</label><input id="pq-step" class="input input-sm w-full" type="number" min="0" step="any" value={body.step ?? ''} oninput={(e) => (body.step = num(e.currentTarget.value))} placeholder={type === 'NUMBER' ? 'any' : '1'} /></div>
	</div>
	{#if type === 'SLIDER'}
		<div class="grid grid-cols-2 gap-2">
			<div><label for="pq-minl">{tr("Left label")}</label><input id="pq-minl" class="input input-sm w-full" bind:value={body.min_label} maxlength="60" /></div>
			<div><label for="pq-maxl">{tr("Right label")}</label><input id="pq-maxl" class="input input-sm w-full" bind:value={body.max_label} maxlength="60" /></div>
		</div>
	{:else}
		<div class="max-w-xs"><label for="pq-unit">{tr("Unit (optional)")}</label><input id="pq-unit" class="input input-sm w-full" bind:value={body.unit} maxlength="20" placeholder={tr("e.g. kg, °C, minutes")} /></div>
	{/if}
{:else if type === 'DATE' || type === 'TIME'}
	<div class="grid grid-cols-2 gap-2">
		<div><label for="pq-from">{tr("Earliest (optional)")}</label><input id="pq-from" class="input input-sm w-full" type={type === 'DATE' ? 'date' : 'time'} bind:value={body.from} /></div>
		<div><label for="pq-to">{tr("Latest (optional)")}</label><input id="pq-to" class="input input-sm w-full" type={type === 'DATE' ? 'date' : 'time'} bind:value={body.to} /></div>
	</div>
{:else if type === 'SHORT_TEXT' || type === 'CODE'}
	<div class="grid grid-cols-2 gap-2">
		{#if type === 'CODE'}<div><label for="pq-lang">{tr("Language label")}</label><input id="pq-lang" class="input input-sm w-full" bind:value={body.language} maxlength="40" /></div>{/if}
		<div><label for="pq-len">{tr("Maximum characters")}</label><input id="pq-len" class="input input-sm w-full" type="number" min="1" max={type === 'CODE' ? 20000 : 500} bind:value={body.max_length} /></div>
	</div>
{:else if type === 'ESSAY'}
	<div class="max-w-xs"><label for="pq-words">{tr("Word limit (0 = none)")}</label><input id="pq-words" class="input input-sm w-full" type="number" min="0" max="5000" bind:value={body.max_words} /></div>
{:else if type === 'WORD_CLOUD'}
	<div class="max-w-xs"><label for="pq-ent">{tr("Words per participant")}</label>
		<select id="pq-ent" class="select select-sm w-full" bind:value={body.max_entries}>{#each [1, 2, 3, 4, 5] as n (n)}<option value={n}>{n}</option>{/each}</select></div>
{:else if type === 'FILE'}
	<fieldset class="m-0 border-0 p-0">
		<legend class="small font-semibold">{tr("Accepted files")}</legend>
		<div class="flex flex-wrap gap-3">
			{#each [['image', 'Images'], ['pdf', 'PDF'], ['document', 'Documents'], ['any', 'Any of these']] as [k, l] (k)}
				<label class="m-0 flex items-center gap-2 font-normal"><input type="checkbox" class="checkbox checkbox-sm" checked={body.accept?.includes(k as 'image')} onchange={(e) => (body.accept = e.currentTarget.checked ? [...(body.accept ?? []), k as 'image'] : (body.accept ?? []).filter((x) => x !== k))} />{l}</label>
			{/each}
		</div>
	</fieldset>
	<div class="max-w-xs"><label for="pq-mb">{tr("Largest file (MB, up to 5)")}</label><input id="pq-mb" class="input input-sm w-full" type="number" min="1" max="5" bind:value={body.max_mb} /></div>
{:else if type === 'AUDIO' || type === 'VIDEO'}
	<div class="max-w-xs"><label for="pq-sec">{tr("Longest recording (seconds, up to {0})", [type === 'AUDIO' ? 60 : 30])}</label><input id="pq-sec" class="input input-sm w-full" type="number" min="5" max={type === 'AUDIO' ? 60 : 30} bind:value={body.max_seconds} /></div>
	<p class="small muted m-0">{tr("Recording needs HTTPS (or localhost) and the participant's permission.")}</p>
{/if}
