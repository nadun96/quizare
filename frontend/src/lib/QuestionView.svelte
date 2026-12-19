<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Renders one question of any type (FR-QZ-03, D-181) and reports
	// every change, so answers save as they are given (NFR-11).
	import { onMount, untrack } from 'svelte';
	import Sortable from 'sortablejs';
	import { isInput, type Response, type StudentQuestion } from './types';
	import PollInput from './poll/PollInput.svelte';
	import type { FileRef, PollAnswer, PollQuestion } from './poll/types';
	import RichText from './richtext/RichText.svelte';
	import MathText from './richtext/MathText.svelte';
	import { optionLabel, textHasMath } from './richtext/plain';
	import { homing, orderFor, pairsFor } from './dragAnswer';

	let {
		question,
		value = null,
		disabled = false,
		onchange,
		upload
	}: {
		question: StudentQuestion;
		value?: Response | null;
		disabled?: boolean;
		onchange: (r: Response) => void;
		/** Stores a file answer; without it files can't be sent (a preview). */
		upload?: (file: Blob, name: string, onProgress: (p: number) => void) => Promise<FileRef>;
	} = $props();

	const asPoll = $derived({ id: question.id, poll_id: '', position: 0, required: false, type: question.type, text: question.text, body: { ...question.body.input, format: question.body.format } } as PollQuestion);
	async function send(file: Blob, name: string, onProgress: (p: number) => void) {
		if (!upload) throw new Error(tr("Files can be sent once the quiz is running."));
		r.input = { file: await upload(file, name, onProgress) };
		emit();
	}

	// Local working copy, reset when the question changes.
	let r = $state<Response>({});
	let qid = '';
	$effect.pre(() => {
		if (question.id !== qid) {
			qid = question.id;
			r = structuredClone($state.snapshot(value) ?? {}) as Response;
		}
	});
	// The items in the student's order. It becomes an answer once they move
	// one, or say the order is right as it is.
	const ordering = $derived(question.type === 'DRAG' && !question.body.zones?.length);
	const order = $derived(orderFor((question.body.options ?? []).map((o) => o.id), r.order));

	// The teacher may change a question while people answer it (a live poll,
	// the editor's preview): placings of things that are gone go too.
	$effect.pre(() => {
		const b = question.body;
		const ids = (cs?: { id: string }[]) => (cs ?? []).map((c) => c.id);
		const [from, to] = question.type === 'MATCH' ? [ids(b.left), ids(b.right)] : [ids(b.options), ids(b.zones)];
		untrack(() => {
			const kept = pairsFor(from, to, r.pairs);
			if (kept && Object.keys(kept).length !== Object.keys(r.pairs ?? {}).length) r.pairs = kept;
		});
	});

	function emit() {
		onchange(structuredClone($state.snapshot(r)) as Response);
	}

	const opts = $derived(question.body.options ?? []);
	const optText = $derived(Object.fromEntries(opts.map((o) => [o.id, o.text])));
	// Formulas in a select's choices (D-112): letters in the select, the typeset list beside it.
	const rightMath = $derived((question.body.right ?? []).some((c) => textHasMath(c.text)));
	const optsMath = $derived(opts.some((c) => textHasMath(c.text)));
	const stemImages = $derived(question.resources.filter((x) => x.role === 'Q'));
	const optionImage = (i: number) => question.resources.find((x) => x.role === 'O' && x.n === i + 1);

	const isBlank = $derived(question.type === 'BLANK_OPT' || question.type === 'BLANK_TEXT');

	function toggle(id: string) {
		if (question.type === 'SINGLE') r.selected = [id];
		else {
			const s = new Set(r.selected ?? []);
			if (s.has(id)) s.delete(id);
			else s.add(id);
			r.selected = opts.map((o) => o.id).filter((x) => s.has(x));
		}
		emit();
	}

	function setPair(k: string, v: string) {
		r.pairs = { ...(r.pairs ?? {}), [k]: v };
		if (!v) delete r.pairs[k];
		emit();
	}

	function setBlank(b: string, v: string) {
		r.blanks = { ...(r.blanks ?? {}), [b]: v };
		emit();
	}

	let textTimer: ReturnType<typeof setTimeout> | null = null;
	function setText(v: string) {
		r.text = v;
		if (textTimer) clearTimeout(textTimer);
		textTimer = setTimeout(emit, 600); // essays: debounce keystrokes
	}
	const words = $derived((r.text ?? '').trim() ? (r.text ?? '').trim().split(/\s+/).length : 0);

	// Drag and drop (SortableJS: best mobile touch support, ADR-11).
	let orderList = $state<HTMLElement>();
	let zoneEls: Record<string, HTMLElement> = $state({});
	let poolEl = $state<HTMLElement>();
	let sortables: Sortable[] = [];

	function mountSortables() {
		for (const s of sortables) s.destroy();
		sortables = [];
		if (question.type !== 'DRAG' || disabled) return;
		const home = homing();
		const onStart = (ev: Sortable.SortableEvent) => home.start(ev.item);
		if (ordering) {
			if (!orderList) return;
			sortables.push(
				Sortable.create(orderList, {
					animation: 150,
					onStart,
					onEnd: (ev) => {
						const moved = [...orderList!.querySelectorAll<HTMLElement>('[data-id]')].map((el) => el.dataset.id!);
						home.back(ev.item);
						if (moved.join() === order.join()) return;
						r.order = moved;
						emit();
					}
				})
			);
			return;
		}
		const lists = [poolEl, ...Object.values(zoneEls)].filter(Boolean) as HTMLElement[];
		for (const el of lists) {
			sortables.push(
				Sortable.create(el, {
					group: 'drag-' + question.id,
					animation: 150,
					sort: false, // the order inside a box isn't part of the answer
					onStart,
					onAdd: (ev) => {
						const id = (ev.item as HTMLElement).dataset.id!;
						const zone = (ev.to as HTMLElement).dataset.zone ?? '';
						home.back(ev.item);
						setPair(id, zone);
					}
				})
			);
		}
	}
	onMount(() => () => sortables.forEach((s) => s.destroy()));
	$effect(() => {
		// Again when the question, its boxes or whether it can be answered change.
		void [question.id, question.type, disabled, (question.body.zones ?? []).map((z) => z.id).join()];
		queueMicrotask(() => untrack(mountSortables));
	});

	const placed = (zone: string) => opts.filter((o) => r.pairs?.[o.id] === zone);
	const unplaced = $derived(opts.filter((o) => !r.pairs?.[o.id]));
</script>

<div class="question vstack">
	{#if !isBlank && !isInput(question.type)}
		<RichText class="qtext" text={question.text} format={question.body.format} />
	{/if}
	{#each stemImages as img (img.id)}
		<img class="res" src={img.url} alt={img.alt_text} loading="eager" referrerpolicy="no-referrer" />
	{/each}

	{#if isInput(question.type)}
		<PollInput question={asPoll} value={r.input} {disabled} onchange={(a: PollAnswer) => { r.input = a; emit(); }} upload={send} />
	{:else if question.type === 'SINGLE' || question.type === 'MULTI'}
		<p class="muted small">{question.type === 'SINGLE' ? tr("Choose one answer.") : tr("Choose all that apply.")}</p>
		<div class="choices" role={question.type === 'SINGLE' ? 'radiogroup' : 'group'}>
			{#each opts as o, i (o.id)}
				<label class="choice" class:on={r.selected?.includes(o.id)}>
					<input
						class="sr-only"
						type={question.type === 'SINGLE' ? 'radio' : 'checkbox'}
						name={'q' + question.id}
						checked={r.selected?.includes(o.id) ?? false}
						{disabled}
						onchange={() => toggle(o.id)}
					/>
					<span class="letter" class:square={question.type === 'MULTI'} aria-hidden="true">{#if r.selected?.includes(o.id)}<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5" /></svg>{:else}{String.fromCharCode(65 + i)}{/if}</span>
					<span class="choice-text"><MathText text={o.text} /></span>
					{#if optionImage(i)}<img class="res small-res" src={optionImage(i)!.url} alt={optionImage(i)!.alt_text} referrerpolicy="no-referrer" />{/if}
				</label>
			{/each}
		</div>
	{:else if question.type === 'MATCH'}
		<p class="muted small">{tr("Match each item on the left with one on the right.")}</p>
		{#if rightMath}
			<ol class="lettered" aria-label={tr("Choices")}>{#each question.body.right ?? [] as rt, i (rt.id)}<li><b>{String.fromCharCode(65 + i)}</b><MathText text={rt.text} /></li>{/each}</ol>
		{/if}
		{#each question.body.left ?? [] as l (l.id)}
			<div class="match">
				<span><MathText text={l.text} /></span>
				<select class="select w-full" aria-label={tr("Match for {0}", [optionLabel(l.text, 0, false)])} value={r.pairs?.[l.id] ?? ''} {disabled} onchange={(e) => setPair(l.id, e.currentTarget.value)}>
					<option value="">{tr("Choose…")}</option>
					{#each question.body.right ?? [] as rt, i (rt.id)}<option value={rt.id}>{optionLabel(rt.text, i, rightMath)}</option>{/each}
				</select>
			</div>
		{/each}
	{:else if isBlank}
		{#if question.type === 'BLANK_OPT' && optsMath}
			<ol class="lettered" aria-label={tr("Choices")}>{#each opts as o, i (o.id)}<li><b>{String.fromCharCode(65 + i)}</b><MathText text={o.text} /></li>{/each}</ol>
		{/if}
		<RichText class="qtext blanks" text={question.text} format={question.body.format}>
			{#snippet blank(b)}
				{#if question.type === 'BLANK_OPT'}
					<select class="select" aria-label={tr("Blank {0}", [b])} value={r.blanks?.[b] ?? ''} {disabled} onchange={(e) => setBlank(b, e.currentTarget.value)}>
						<option value="">…</option>
						{#each opts as o, i (o.id)}<option value={o.id}>{optionLabel(o.text, i, optsMath)}</option>{/each}
					</select>
				{:else}
					<input class="blank" aria-label={tr("Blank {0}", [b])} value={r.blanks?.[b] ?? ''} {disabled}
						autocomplete="off" autocapitalize="off" spellcheck="false"
						oninput={(e) => setBlank(b, e.currentTarget.value)} />
				{/if}
			{/snippet}
		</RichText>
	{:else if question.type === 'DRAG'}
		{#if !question.body.zones?.length}
			<p class="muted small">{tr("Drag the items into the right order.")}</p>
			<ol class="drag-list" bind:this={orderList}>
				{#each order as id (id)}<li class="drag-item" class:fixed={disabled} data-id={id}>☰ <MathText text={optText[id] ?? ''} /></li>{/each}
			</ol>
			{#if !r.order?.length && !disabled}
				<button type="button" class="btn btn-sm self-start" onclick={() => { r.order = [...order]; emit(); }}>{tr("This order is right")}</button>
			{/if}
		{:else}
			<p class="muted small">{tr("Drag each item into the right box.")}</p>
			<div class="drag-pool" bind:this={poolEl} data-zone="">
				{#each unplaced as o (o.id)}<div class="drag-item" data-id={o.id}>☰ <MathText text={o.text} /></div>{/each}
			</div>
			<div class="zones">
				{#each question.body.zones as z (z.id)}
					<div class="zone">
						<strong><MathText text={z.text} /></strong>
						<div class="zone-drop" bind:this={zoneEls[z.id]} data-zone={z.id}>
							{#each placed(z.id) as o (o.id)}<div class="drag-item" data-id={o.id}>☰ <MathText text={o.text} /></div>{/each}
						</div>
					</div>
				{/each}
			</div>
		{/if}
	{:else if question.type === 'ESSAY'}
		<textarea class="textarea w-full essay" aria-label={tr("Your answer")} value={r.text ?? ''} {disabled} oninput={(e) => setText(e.currentTarget.value)} onblur={emit} rows="8"></textarea>
		{#if r.text && textHasMath(r.text)}
			<div class="math-preview small" aria-live="polite"><span class="muted">{tr("How your formulas read:")}</span> <MathText text={r.text} /></div>
		{:else}
			<p class="small muted m-0">{tr("Formulas: write them between dollar signs, like $x^2 + 1$.")}</p>
		{/if}
		<div class="flex items-center gap-3 small muted" class:over={!!question.body.word_limit && words > question.body.word_limit}>
			<span class="tabular" aria-live="polite">{tr("{0} word{1}{2}", [words, words === 1 ? '' : 's', question.body.word_limit ? tr(" of {0}", [question.body.word_limit]) : ''])}</span>
			{#if question.body.word_limit}<progress class="progress flex-1" class:progress-error={words > question.body.word_limit} class:progress-primary={words <= question.body.word_limit} value={Math.min(words, question.body.word_limit)} max={question.body.word_limit} aria-hidden="true"></progress>{/if}
		</div>
	{/if}
</div>

<style>
	.question :global(.qtext) { font-size: 1.1rem; }
	.lettered { list-style: none; margin: 0; padding: 0.5rem 0.75rem; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.35rem; background: var(--color-base-200); }
	.lettered li { display: flex; gap: 0.6rem; align-items: baseline; }
	.lettered b { flex: none; min-width: 1.2rem; }
	.math-preview { padding: 0.5rem 0.75rem; border-left: 3px solid var(--color-primary); background: var(--color-base-200); white-space: pre-wrap; }
	.question :global(.blanks) { line-height: 2.6; }
	.question :global(.blanks select), .question :global(.blank) { width: auto; min-width: 7rem; max-width: 100%; display: inline-block; margin: 0 0.25rem; line-height: 1.3; padding: 0.35rem 0.6rem; min-height: 2.4rem; vertical-align: middle; }
	.res { max-width: 100%; max-height: 50vh; border-radius: 8px; }
	.small-res { max-height: 80px; }
	/* Answer tiles: 56 px targets, a letter marker (A, B, C…) so options can be
	   named aloud and told apart without colour, and a check when selected. */
	.choices { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.625rem; }
	.choice { display: flex; gap: 0.875rem; align-items: center; font-weight: 400; font-size: 1.05rem; line-height: 1.45; padding: 0.75rem 1rem; border: 1.5px solid var(--color-base-300); border-radius: var(--radius-box); background: var(--color-base-100); min-height: 3.5rem; margin: 0; cursor: pointer; transition: border-color var(--motion-fast), background-color var(--motion-fast), transform var(--motion-fast) var(--ease-out), box-shadow var(--motion-fast); }
	.choice:hover { border-color: color-mix(in oklab, var(--color-primary) 45%, var(--color-base-300)); }
	.choice:active { transform: scale(0.99); }
	.choice:has(input:focus-visible) { outline: 3px solid var(--color-primary); outline-offset: 2px; }
	.choice:has(input:disabled) { cursor: default; opacity: 0.7; }
	.choice.on { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 7%, var(--color-base-100)); box-shadow: 0 0 0 1px var(--color-primary); }
	.letter { flex: none; width: 2rem; height: 2rem; display: grid; place-items: center; border-radius: 999px; font-weight: 700; font-size: 0.875rem; border: 1.5px solid var(--color-field); color: var(--color-muted); transition: background-color var(--motion-fast), color var(--motion-fast), transform var(--motion) var(--ease-out); }
	.letter.square { border-radius: 0.45rem; }
	.on .letter { background: var(--color-primary); border-color: var(--color-primary); color: var(--color-primary-content); animation: pop var(--motion) var(--ease-out); }
	@keyframes pop { 0% { transform: scale(0.7); } 70% { transform: scale(1.12); } 100% { transform: scale(1); } }
	.choice-text { flex: 1; min-width: 0; overflow-wrap: anywhere; }
	.match { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 0.5rem 0.75rem; align-items: center; margin-bottom: 0.625rem; }
	@media (max-width: 480px) { .match { grid-template-columns: 1fr; gap: 0.25rem; margin-bottom: 1rem; } }
	.drag-list { padding: 0; list-style: none; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.5rem; }
	.drag-item { padding: 0.75rem 1rem; min-height: 3rem; display: flex; align-items: center; border: 1.5px solid var(--color-base-300); border-radius: var(--radius-field); background: var(--color-base-100); cursor: grab; touch-action: none; user-select: none; transition: box-shadow var(--motion-fast), border-color var(--motion-fast); }
	.drag-item.fixed { cursor: default; }
	.drag-item:hover { border-color: color-mix(in oklab, var(--color-primary) 45%, var(--color-base-300)); }
	:global(.sortable-chosen) { box-shadow: 0 8px 24px -8px color-mix(in oklab, var(--color-base-content) 35%, transparent); border-color: var(--color-primary) !important; }
	.drag-pool, .zone-drop { min-height: 3.5rem; padding: 0.5rem; border: 2px dashed var(--color-field); border-radius: var(--radius-box); display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.5rem; transition: background-color var(--motion-fast); }
	.zone-drop:has(:global(.sortable-ghost)) { background: color-mix(in oklab, var(--color-primary) 6%, transparent); }
	.essay { font-size: 1.05rem; line-height: 1.6; }
	.zones { display: grid; gap: 0.75rem; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); }
	.over { color: var(--color-error); }
	:global(.sortable-ghost) { opacity: 0.4; }
</style>
