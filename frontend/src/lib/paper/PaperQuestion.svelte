<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// One question on paper (D-183): to write on, with its right answer, or with
	// one person's answer, marks and feedback.
	import { describeKey, describeResponse } from '../answerText';
	import CriteriaMarks from '../marking/CriteriaMarks.svelte';
	import MathText from '../richtext/MathText.svelte';
	import RichText from '../richtext/RichText.svelte';
	import { answerLines, mixed, type PaperAnswer, type PaperQuestion } from './paper';
	import PaperFile from './PaperFile.svelte';

	let { q, n, mode, answer, files = '', showKey, showMarks, showFeedback, showFiles, onfile }: {
		q: PaperQuestion; n: number; mode: 'blank' | 'key' | 'answered'; answer?: PaperAnswer; files?: string;
		showKey: boolean; showMarks: boolean; showFeedback: boolean; showFiles: boolean; onfile?: (id: string, ok: boolean) => void;
	} = $props();
	const r = $derived(answer?.response ?? null);
	const b = $derived(q.body);
	const input = $derived(b.input ?? {});
	const choose = $derived(q.type === 'SINGLE' || q.type === 'MULTI');
	const right = $derived(showKey && q.key && !q.key.any ? new Set(q.key.correct ?? []) : null);
	const key = $derived(showKey ? describeKey(q.type, b, q.key) : '');
	const file = $derived(r?.input?.file);
	const said = $derived(describeResponse(q.type, b, r));
	const pics = $derived(q.resources.filter((x) => x.role === 'Q'));
	const pic = (i: number) => q.resources.find((x) => x.role === 'O' && x.n === i + 1);
	const letter = (i: number) => (i < 26 ? String.fromCharCode(65 + i) : String(i + 1));
	const rows = (k: number) => Array.from({ length: k }, (_, i) => i);
</script>

<section class="q">
	<div class="head">
		<span class="n">{n}.</span>
		<div class="stem"><RichText text={q.text} format={q.format} blanks="line" />{#each pics as x (x.id)}<img class="pic" src={x.url} alt={x.alt_text} referrerpolicy="no-referrer" />{/each}</div>
		{#if showMarks && q.max != null}
			<span class="marks">{#if mode === 'answered'}{answer?.pending ? tr("not marked") : (answer?.score ?? 0)} / {q.max}{:else}({q.max}){/if}</span>
		{/if}
	</div>

	{#if choose}
		<ul class="opts">
			{#each b.options ?? input.options ?? [] as o, i (o.id)}
				{@const picked = mode === 'answered' && !!r?.selected?.includes(o.id)}
				<li class:picked>
					<span class="box" class:round={q.type === 'SINGLE'} aria-hidden="true">{picked ? (q.type === 'SINGLE' ? '●' : '✕') : ''}</span>
					<span>{letter(i)}. <MathText text={o.text} />{#if pic(i)}<img class="pic small" src={pic(i)!.url} alt={pic(i)!.alt_text} referrerpolicy="no-referrer" />{/if}{#if picked}<span class="sr-only">{' '}({tr("chosen")})</span>{/if}{#if right?.has(o.id)}<strong class="ok">{' '}✓<span class="sr-only">{' '}{tr("right answer")}</span></strong>{/if}</span>
				</li>
			{/each}
		</ul>
	{/if}

	{#if mode === 'answered'}
		{#if !choose}
			<div class="answer">
				<span class="label">{tr("Answer")}</span>
				{#if file && showFiles}<PaperFile {file} {files} onready={(id, ok) => onfile?.(id, ok)} />
				{:else if q.type === 'CODE' && r?.input?.text}<pre>{r.input.text}</pre>
				{:else}<div class="said"><MathText text={said} /></div>{/if}
			</div>
		{:else if !r?.selected?.length}<p class="none">{tr("Not answered")}</p>{/if}
	{:else if mode === 'blank' || choose}
		{#if q.type === 'MATCH'}
			<div class="two">
				<ol class="plain">{#each b.left ?? [] as x, i (x.id)}<li><span class="line short"></span> {i + 1}. <MathText text={x.text} /></li>{/each}</ol>
				<ol class="plain">{#each mixed(b.right, q.id) as x, i (x.id)}<li>{letter(i)}. <MathText text={x.text} /></li>{/each}</ol>
			</div>
		{:else if q.type === 'DRAG'}
			{#if b.zones?.length}<p class="hint">{tr("Write the box’s letter beside each item:")} {#each b.zones as z, i (z.id)}<span class="zone">{letter(i)}. <MathText text={z.text} /></span>{/each}</p>
			{:else}<p class="hint">{tr("Number them in the right order.")}</p>{/if}
			<ol class="plain">{#each mixed(b.options, q.id) as x (x.id)}<li><span class="line short"></span> <MathText text={x.text} /></li>{/each}</ol>
		{:else if q.type === 'BLANK_OPT'}<p class="hint">{tr("Choose from:")} {#each b.options ?? [] as x (x.id)}<span class="zone"><MathText text={x.text} /></span>{/each}</p>
		{:else if q.type === 'RATING'}<p class="scale">{#each rows(input.points ?? 5) as i (i)}<span class="num">{i + 1}</span>{/each}</p>
		{:else if q.type === 'LIKERT' || q.type === 'MATRIX'}
			{@const heads = q.type === 'LIKERT' ? (input.scale ?? []) : (input.columns ?? []).map((c) => c.text)}
			<table class="table-paper"><thead><tr><th></th>{#each heads as h, i (i)}<th>{h}</th>{/each}</tr></thead><tbody>{#each input.rows ?? [] as x (x.id)}<tr><th>{x.text}</th>{#each heads as _, i (i)}<td>{#if input.mode !== 'text'}<span class="box" class:round={input.mode !== 'multi'}></span>{/if}</td>{/each}</tr>{/each}</tbody></table>
		{:else if q.type === 'FILE' || q.type === 'AUDIO' || q.type === 'VIDEO'}<p class="hint">{q.type === 'FILE' ? tr("Attach your work to this paper.") : tr("A recording: hand it in as your teacher asks.")}</p>
		{:else if !choose && q.type !== 'BLANK_TEXT'}
			{#each rows(answerLines(q)) as i (i)}<div class="rule">{#if i === 0 && input.unit}<span class="unit">{input.unit}</span>{/if}</div>{/each}
		{/if}
	{/if}

	{#if key && (!choose || q.key?.any)}<p class="key"><span class="label">{tr("Right answer")}</span> <MathText text={key} /></p>{/if}
	{#if mode === 'key' && q.key?.rubric}<p class="key"><span class="label">{tr("Rubric")}</span> <span class="pre">{q.key.rubric}</span></p>{/if}
	{#if mode === 'key' && q.key?.criteria?.length}<ul class="key crit">{#each q.key.criteria as c (c.id)}<li><strong>{c.name}</strong> ({c.marks}) {c.description ?? ''}</li>{/each}</ul>{/if}
	{#if mode === 'answered' && showMarks && answer?.criteria?.length}<CriteriaMarks criteria={answer.criteria} />{/if}
	{#if mode === 'answered' && showFeedback && (answer?.feedback || answer?.ai)}
		<div class="fb"><span class="label">{tr("Feedback")}</span>{#if answer.feedback}<RichText text={answer.feedback} format={q.format} />{/if}{#if answer.ai}<p class="pre m-0">{answer.ai}</p>{/if}</div>
	{/if}
</section>

<style>
	.q { margin: 0 0 1.1rem; }
	.head { display: flex; gap: 0.5rem; align-items: flex-start; break-after: avoid; }
	.n { font-weight: 700; flex: none; }
	.stem { flex: 1; min-width: 0; }
	.marks { flex: none; font-weight: 600; white-space: nowrap; font-variant-numeric: tabular-nums; }
	.opts, .plain { list-style: none; margin: 0.35rem 0 0 1.6rem; padding: 0; display: grid; gap: 0.25rem; }
	.opts li { display: flex; gap: 0.5rem; align-items: flex-start; break-inside: avoid; }
	.picked { font-weight: 600; }
	.box { flex: none; display: inline-grid; place-items: center; width: 1em; height: 1em; margin-top: 0.2em; border: 1.2px solid #333; font-size: 0.85em; line-height: 1; font-weight: 700; }
	.round { border-radius: 50%; }
	.ok { color: #14713a; }
	.answer, .key, .fb, .hint, .none, .two, .rule, .scale, .table-paper { margin: 0.4rem 0 0 1.6rem; }
	.label { font-size: 0.78em; font-weight: 700; color: #555; margin-right: 0.35rem; }
	.said, .pre { white-space: pre-wrap; overflow-wrap: anywhere; }
	.said { display: inline; }
	.none { color: #777; font-style: italic; }
	.key { color: #14713a; overflow-wrap: anywhere; }
	.key .label { color: inherit; }
	.crit { padding-left: 1rem; }
	.fb { padding-left: 0.6rem; border-left: 3px solid #9db7d8; }
	pre { margin: 0.25rem 0; padding: 0.5rem; border: 1px solid #ccc; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 0.85em; background: none; color: inherit; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 1.5rem; }
	.two .plain { margin-left: 0; }
	.line.short { display: inline-block; width: 2.2rem; border-bottom: 1px solid #333; }
	.rule { height: 1.9em; border-bottom: 1px solid #999; text-align: right; }
	.unit { color: #555; }
	.zone { display: inline-block; margin: 0 0.6rem 0.2rem 0; padding: 0 0.35rem; border: 1px solid #bbb; }
	.hint { color: #444; }
	.scale { display: flex; gap: 0.6rem; }
	.num { display: grid; place-items: center; width: 1.8em; height: 1.8em; border: 1px solid #333; border-radius: 50%; }
	.table-paper { border-collapse: collapse; width: calc(100% - 1.6rem); font-size: 0.9em; }
	.table-paper th, .table-paper td { border: 1px solid #aaa; padding: 0.3rem 0.4rem; text-align: center; font-weight: 400; height: 1.8rem; background: none; color: inherit; }
	.table-paper tbody th { text-align: left; }
	.table-paper tr { break-inside: avoid; }
	.pic { display: block; max-width: 60%; max-height: 8cm; margin: 0.4rem 0; }
	.pic.small { max-height: 3cm; }
</style>
