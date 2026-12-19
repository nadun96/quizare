<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	import FormulaInput from './richtext/FormulaInput.svelte';
	// One-by-one question authoring for every type (FR-QZ-02/03/04/07/09, D-181).
	import { api, ApiError } from './api';
	import { aiMarks, INPUT_TYPES, isInput, isMedia, isOpinion, QTYPES, QTYPE_LABEL, type Criterion, type QType, type Question } from './types';
	import BodyFields from './poll/BodyFields.svelte';
	import KeyEditor from './poll/KeyEditor.svelte';
	import PollInput from './poll/PollInput.svelte';
	import { TYPE_META, withIds } from './poll/meta';
	import { cleanKey, SCORABLE } from './poll/scoring';
	import type { PollBody, PollKey, PollQuestion } from './poll/types';
	import CriteriaEditor from './marking/CriteriaEditor.svelte';
	import { cleanCriteria, totalMarks } from './marking/criteria';
	import RichTextEditor from './richtext/RichTextEditor.svelte';
	import { pairsFrom, pairsTo, type Pair } from './matchPairs';
	import { driveStatus, pickFiles, shareByLink } from './drive';
	import { toast } from './ui/toast.svelte';

	let { quizId, question = null, onsaved, oncancel, categories = [], files = true }: { /** Uploads and recordings can be asked for (not in a tutorial). */ files?: boolean; quizId: string; question?: Question | null; onsaved: (q: Question) => void; oncancel: () => void; categories?: string[] } = $props();

	// Links to Google Drive files in the text (D-71), for teachers who connected Drive.
	let drive = $state(false);
	$effect(() => {
		driveStatus().then((s) => (drive = s.connected && !s.reconnect));
	});
	async function driveLink() {
		try {
			const [f] = await pickFiles({ kind: 'any', title: 'Choose a file to link' });
			if (!f) return null;
			const shared = await shareByLink(f.id);
			toast(tr("Shared by link: students can open it without a Google account"), 'info');
			return { text: shared.name, href: shared.web_link };
		} catch (e) {
			toast(e instanceof ApiError ? e.message : e instanceof Error ? e.message : tr("Google Drive didn’t answer"), 'error');
			return null;
		}
	}

	type Row = { text: string; correct: boolean; zone: string };
	// The form is seeded once; the parent re-keys this component per question.
	// svelte-ignore state_referenced_locally
	const q = question;
	let code = $state(q?.code ?? '');
	let type = $state<QType>(q?.type ?? 'SINGLE');
	let text = $state(q?.text ?? '');
	let marks = $state(q?.marks ?? 1);
	let category = $state(q?.category ?? '');
	let negative = $state(q?.negative_marks ?? 0);
	let partial = $state<boolean | null>(q ? q.partial_credit : null);
	let timeLimit = $state<number | ''>((q?.settings?.question_time_limit_sec as number) ?? '');
	let evaluation = $state<string>(q?.key?.any ? 'any' : ((q?.settings?.evaluation_method as string) ?? ''));
	// The types shared with polls (D-181) keep their options and key here.
	let inputBody = $state<PollBody>(withIds(structuredClone($state.snapshot(q?.body?.input) ?? {}) as PollBody));
	let inputKey = $state<PollKey>(structuredClone($state.snapshot(q?.key?.input) ?? {}) as PollKey);
	function chosen() {
		if (!isInput(type)) return;
		inputBody = withIds(TYPE_META[type].body());
		inputKey = {};
	}
	const keyed = $derived(isInput(type) && SCORABLE.has(type));
	const inputPreview = $derived({ id: 'preview', poll_id: '', position: 0, required: false, type, text: text || '…', body: { ...withIds($state.snapshot(inputBody) as PollBody), format: 'markdown' } } as PollQuestion);
	let fbCorrect = $state(q?.feedback?.correct ?? '');
	let fbIncorrect = $state(q?.feedback?.incorrect ?? '');
	let modelAnswer = $state(q?.key?.model_answer ?? '');
	let rubric = $state(q?.key?.rubric ?? '');
	let criteria = $state<Criterion[]>((q?.key?.criteria ?? []).map((c) => ({ ...c, description: c.description ?? '' })));
	// Criteria decide the marks, so the two can't disagree.
	const byCriteria = $derived(criteria.some((c) => c.name.trim()));
	let feedbackMode = $state((q?.settings?.feedback_mode as string) ?? '');
	let guidance = $state((q?.settings?.ai_guidance as string) ?? '');
	let wordLimit = $state(q?.body?.word_limit ?? 0);
	let caseSensitive = $state(q?.key?.case_sensitive ?? false);
	let tolerance = $state(q?.key?.tolerance ?? 0);
	let dragMode = $state<'order' | 'zones'>(q?.body?.zones?.length ? 'zones' : 'order');
	// Plain-text questions (CSV import) open converted; saving stores Markdown.
	const format = q?.body?.format ?? '';

	// Options (SINGLE/MULTI/BLANK_OPT), items (DRAG) — in authored order.
	let rows = $state<Row[]>(
		q?.body?.options?.map((o) => ({
			text: o.text,
			correct: q.key?.correct?.includes(o.id) ?? false,
			zone: q.key?.pairs?.[o.id] ? String(q.body.zones!.findIndex((z) => z.id === q.key.pairs![o.id])) : ''
		})) ?? [{ text: '', correct: true, zone: '' }, { text: '', correct: false, zone: '' }]
	);
	if (q?.type === 'DRAG' && !q.body.zones?.length && q.key.order) {
		const byId = Object.fromEntries(q.body.options!.map((o) => [o.id, o.text]));
		rows = q.key.order.map((id) => ({ text: byId[id], correct: false, zone: '' }));
	}
	const matches = q?.type === 'MATCH' ? pairsFrom(q.body.left ?? [], q.body.right ?? [], q.key.pairs) : null;
	let pairs = $state<Pair[]>(matches?.pairs ?? [{ left: '', right: '' }, { left: '', right: '' }]);
	// Choices on the right that match nothing.
	let extras = $state<string[]>(matches?.extras ?? []);
	let zones = $state<string[]>(q?.body?.zones?.map((z) => z.text) ?? ['', '']);
	let blankKeys = $state<Record<string, string>>(
		Object.fromEntries(
			Object.entries(q?.key?.blanks ?? {}).map(([b, v]) => [b, q?.type === 'BLANK_OPT' ? String(q.body.options!.findIndex((o) => o.id === v[0])) : v.join(' | ')])
		)
	);

	const blanks = $derived([...new Set([...text.matchAll(/\[\[(\d{1,2})\]\]/g)].map((m) => m[1]))]);
	let errors = $state<Record<string, string>>({});
	let saving = $state(false);

	function payload() {
		const opt = rows.map((r, i) => ({ id: 'o' + (i + 1), text: r.text }));
		const body: Record<string, unknown> = { format: 'markdown' };
		const key: Record<string, unknown> = {};
		switch (type) {
			case 'SINGLE':
			case 'MULTI':
				body.options = opt;
				key.correct = rows.flatMap((r, i) => (r.correct ? ['o' + (i + 1)] : []));
				break;
			case 'MATCH': {
				const m = pairsTo(pairs, extras);
				body.left = m.left;
				body.right = m.right;
				key.pairs = m.pairs;
				break;
			}
			case 'BLANK_OPT':
				body.options = opt;
				key.blanks = Object.fromEntries(blanks.map((b) => [b, blankKeys[b] !== undefined && blankKeys[b] !== '' ? ['o' + (Number(blankKeys[b]) + 1)] : []]));
				break;
			case 'BLANK_TEXT':
				key.blanks = Object.fromEntries(blanks.map((b) => [b, (blankKeys[b] ?? '').split('|').map((s) => s.trim()).filter(Boolean)]));
				key.case_sensitive = caseSensitive;
				key.tolerance = tolerance;
				if (modelAnswer) key.model_answer = modelAnswer;
				if (rubric) key.rubric = rubric;
				if (byCriteria) key.criteria = cleanCriteria(criteria);
				break;
			case 'DRAG':
				body.options = opt;
				if (dragMode === 'zones') {
					body.zones = zones.map((z, i) => ({ id: 'z' + (i + 1), text: z }));
					key.pairs = Object.fromEntries(rows.flatMap((r, i) => (r.zone !== '' ? [['o' + (i + 1), 'z' + (Number(r.zone) + 1)]] : [])));
				} else key.order = opt.map((o) => o.id);
				break;
			case 'ESSAY':
				body.word_limit = Math.round(wordLimit || 0);
				key.model_answer = modelAnswer;
				key.rubric = rubric;
				if (byCriteria) key.criteria = cleanCriteria(criteria);
				break;
		}
		if (isInput(type)) {
			const b = withIds($state.snapshot(inputBody) as PollBody);
			// Whole numbers are all the server takes here.
			for (const k of ['max_length', 'max_entries', 'max_mb', 'max_seconds'] as const) if (b[k] != null) b[k] = Math.round(Number(b[k]) || 0);
			body.input = b;
			const k = cleanKey(type, b, $state.snapshot(inputKey) as PollKey);
			if (k && evaluation !== 'any') key.input = k;
			if (aiMarks(type)) {
				if (modelAnswer) key.model_answer = modelAnswer;
				if (rubric) key.rubric = rubric;
				if (byCriteria && rubricShown) key.criteria = cleanCriteria(criteria);
			}
		}
		if (evaluation === 'any') key.any = true;
		// Settings this form doesn't show (the option order, a model) stay as they are.
		const settings: Record<string, unknown> = { ...q?.settings, question_time_limit_sec: undefined, evaluation_method: undefined, feedback_mode: feedbackMode || undefined, ai_guidance: guidance.trim() || undefined };
		if (timeLimit !== '' && Number(timeLimit) > 0) settings.question_time_limit_sec = Math.round(Number(timeLimit));
		if (evaluation && evaluation !== 'any') settings.evaluation_method = evaluation;
		return {
			code, type, text, body, key, category: category.trim(), marks: key.criteria ? totalMarks(criteria) : Number(marks), negative_marks: Number(negative) || 0,
			...(partial === null ? {} : { partial_credit: partial }),
			feedback: { correct: fbCorrect, incorrect: fbIncorrect, options: q?.feedback?.options, bands: q?.feedback?.bands },
			settings
		};
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!text.trim()) {
			errors = { text: 'question text is required' };
			return;
		}
		saving = true;
		errors = {};
		try {
			const saved = q
				? await api.put<Question>('/api/teacher/questions/' + q.id, payload())
				: await api.post<Question>('/api/teacher/quizzes/' + quizId + '/questions', payload());
			onsaved(saved);
		} catch (err) {
			errors = err instanceof ApiError ? (Object.keys(err.fields).length ? err.fields : { _: err.message }) : { _: 'Save failed' };
		} finally {
			saving = false;
		}
	}
	const rubricShown = $derived(type === 'ESSAY' || type === 'CODE' || ((type === 'BLANK_TEXT' || type === 'SHORT_TEXT') && evaluation === 'llm'));
	const usesOptions = $derived(type === 'SINGLE' || type === 'MULTI' || type === 'BLANK_OPT' || type === 'DRAG');
	const errorList = $derived(Object.entries(errors));
</script>

<form class="vstack" onsubmit={save}>
	<div class="row">
		<div style="width:9rem"><label for="code">{tr("Code")}</label><input class="input w-full" id="code" bind:value={code} required placeholder="Q001" /></div>
		<div style="flex:1;min-width:12rem"><label for="type">{tr("Type")}</label>
			<select class="select w-full" id="type" bind:value={type} onchange={chosen} disabled={!!q}>
				<optgroup label={tr("Quiz questions")}>{#each QTYPES.filter((t) => !isInput(t)) as t (t)}<option value={t}>{tr(QTYPE_LABEL[t])}</option>{/each}</optgroup>
				<optgroup label={tr("More inputs")}>{#each INPUT_TYPES.filter((t) => files || !isMedia(t)) as t (t)}<option value={t}>{tr(QTYPE_LABEL[t])}</option>{/each}</optgroup>
			</select></div>
		<div style="width:7rem"><label for="marks">{tr("Marks")}</label>{#if rubricShown && byCriteria}<input class="input w-full" id="marks" value={totalMarks(criteria)} disabled title={tr("The rubric’s criteria add up to this")} />{:else}<input class="input w-full" id="marks" type="number" min="0.25" step="0.25" bind:value={marks} />{/if}</div>
		<div style="width:12rem"><label for="category">{tr("Category")}</label><input class="input w-full" id="category" list="category-list" maxlength="60" bind:value={category} placeholder={tr("e.g. Easy, Plants")} aria-describedby="category-hint" />
			<datalist id="category-list">{#each categories as c (c)}<option value={c}></option>{/each}</datalist>
			<span class="small muted" id="category-hint">{tr("Optional. Pools draw by category.")}</span></div>
	</div>
	<div>
		<label for="text">{tr("Question text")}</label>
		<RichTextEditor id="text" label={tr("Question text")} bind:value={text} {format} required blanks={type === 'BLANK_OPT' || type === 'BLANK_TEXT'} placeholder={tr("Write the question…")} onlink={drive ? driveLink : undefined} />
		{#if type === 'BLANK_OPT' || type === 'BLANK_TEXT'}<p class="small muted">{tr("Add blanks with")} <strong>{tr("+ Blank")}</strong> {tr("or by typing [[1]], [[2]] …")}</p>{/if}
	</div>

	{#if usesOptions}
		<fieldset class="vstack">
			<legend><strong>{type === 'DRAG' ? (dragMode === 'order' ? tr("Items, in the correct order") : tr("Items")) : tr("Options")}</strong></legend>
			<p class="small muted m-0">{tr("Formulas go between dollar signs, like")} <code>{'$x^2 + 1$'}</code>{tr(", or")} <code>{'$$\\frac{a}{b}$$'}</code> {tr("on a line of their own; Σ starts one.")}</p>
			{#if type === 'DRAG'}
				<div class="row small">
					<label class="row" style="font-weight:400"><input class="radio" type="radio" bind:group={dragMode} value="order" /> {tr("Put in order")}</label>
					<label class="row" style="font-weight:400"><input class="radio" type="radio" bind:group={dragMode} value="zones" /> {tr("Sort into boxes")}</label>
				</div>
			{/if}
			{#each rows as r, i (i)}
				<div class="row">
					{#if type === 'SINGLE'}<input class="radio" type="radio" name="correct" aria-label={tr("Correct")} checked={r.correct} onchange={() => rows.forEach((x, j) => (x.correct = j === i))} />{/if}
					{#if type === 'MULTI'}<input class="checkbox" type="checkbox" aria-label={tr("Correct")} bind:checked={r.correct} />{/if}
					<FormulaInput label={(type === 'DRAG' ? 'Item ' : 'Option ') + (i + 1)} bind:value={r.text} required />
					{#if type === 'DRAG' && dragMode === 'zones'}
						<select class="select w-full" style="width:10rem" aria-label={tr("Box")} bind:value={r.zone}>
							<option value="">{tr("Box…")}</option>
							{#each zones as z, zi (zi)}<option value={String(zi)}>{z || tr("Box {0}", [zi + 1])}</option>{/each}
						</select>
					{/if}
					<button type="button" class="btn btn-sm" onclick={() => rows.splice(i, 1)} disabled={rows.length <= 2}>✕</button>
				</div>
			{/each}
			<button type="button" class="btn btn-sm" onclick={() => rows.push({ text: '', correct: false, zone: '' })}>{tr("Add {0}", [type === 'DRAG' ? 'item' : 'option'])}</button>
			{#if type === 'DRAG' && dragMode === 'zones'}
				<strong>{tr("Boxes")}</strong>
				{#each zones as _z, i (i)}
					<div class="row"><FormulaInput label={tr("Box {0}", [i + 1])} bind:value={zones[i]} required /><button type="button" class="btn btn-sm" onclick={() => zones.splice(i, 1)} disabled={zones.length <= 1}>✕</button></div>
				{/each}
				<button type="button" class="btn btn-sm" onclick={() => zones.push('')}>{tr("Add box")}</button>
			{/if}
		</fieldset>
	{/if}

	{#if isInput(type)}
		<div class="shared">
			<div class="vstack">
				<BodyFields {type} bind:body={inputBody} />
				{#if keyed && evaluation !== 'any' && evaluation !== 'llm' && evaluation !== 'manual'}
					<KeyEditor {type} body={withIds($state.snapshot(inputBody) as PollBody)} bind:key={inputKey} />
				{:else if isOpinion(type) && evaluation !== 'manual'}
					<p class="small muted m-0">{tr("There is no right answer: everyone who answers gets the marks.")}</p>
				{:else if isMedia(type)}
					<p class="small muted m-0">{tr("You mark these yourself in Results. Students may leave the page to choose a file or record on this question.")}</p>
				{/if}
			</div>
			<aside class="seen" aria-label={tr("Preview")}>
				<p class="small muted m-0 mb-2">{tr("What students see")}</p>
				{#key type}<PollInput question={inputPreview} value={undefined} onchange={() => {}} upload={async () => { throw new Error(tr("Files can be sent once the quiz is running.")); }} />{/key}
			</aside>
		</div>
	{/if}

	{#if type === 'MATCH'}
		<fieldset class="vstack">
			<legend><strong>{tr("Correct pairs")}</strong> <span class="small muted">{tr("(the right side is shuffled for students)")}</span></legend>
			{#each pairs as p, i (i)}
				<div class="row items-start"><FormulaInput label={tr("Left {0}", [i + 1])} bind:value={p.left} required /> <span class="mt-2">→</span> <FormulaInput label={tr("Right {0}", [i + 1])} bind:value={p.right} required />
					<button type="button" class="btn btn-sm" onclick={() => pairs.splice(i, 1)} disabled={pairs.length <= 2}>✕</button></div>
			{/each}
			<button type="button" class="btn btn-sm" onclick={() => pairs.push({ left: '', right: '' })}>{tr("Add pair")}</button>
			<p class="small muted m-0">{tr("Items can share a match: write the same text on the right. Extra choices match nothing and make guessing harder.")}</p>
			{#each extras as _x, i (i)}
				<div class="row items-start"><FormulaInput label={tr("Extra choice {0}", [i + 1])} bind:value={extras[i]} /><button type="button" class="btn btn-sm" aria-label={tr("Remove extra choice {0}", [i + 1])} onclick={() => extras.splice(i, 1)}>✕</button></div>
			{/each}
			<button type="button" class="btn btn-sm" onclick={() => extras.push('')}>{tr("Add an extra choice")}</button>
		</fieldset>
	{/if}

	{#if (type === 'BLANK_OPT' || type === 'BLANK_TEXT') && blanks.length}
		<fieldset class="vstack">
			<legend><strong>{tr("Answers per blank")}</strong></legend>
			{#each blanks as b (b)}
				<div class="row">
					<span style="width:4rem">[[{b}]]</span>
					{#if type === 'BLANK_OPT'}
						<select class="select w-full" style="flex:1" bind:value={blankKeys[b]} aria-label={tr("Answer for blank {0}", [b])}>
							<option value="">{tr("Choose…")}</option>
							{#each rows as r, i (i)}<option value={String(i)}>{r.text || tr("Option {0}", [i + 1])}</option>{/each}
						</select>
					{:else}
						<input class="input w-full" style="flex:1" bind:value={blankKeys[b]} placeholder={tr("accepted answers, separated by |")} aria-label={tr("Answers for blank {0}", [b])} />
					{/if}
				</div>
			{/each}
			{#if type === 'BLANK_TEXT'}
				<div class="row">
					<label class="row" style="font-weight:400"><input class="checkbox" type="checkbox" bind:checked={caseSensitive} /> {tr("Case-sensitive")}</label>
					<label for="tol" style="font-weight:400">{tr("Spelling tolerance")}</label>
					<select class="select w-full" id="tol" style="width:6rem" bind:value={tolerance}><option value={0}>0</option><option value={1}>1</option><option value={2}>2</option><option value={3}>3</option></select>
				</div>
			{/if}
		</fieldset>
	{/if}

	{#if rubricShown}
		<div><label for="model">{tr("Model answer")}</label><textarea class="textarea w-full" id="model" bind:value={modelAnswer} rows="3"></textarea></div>
		<div><label for="rubric">{tr("Notes for the marker")}</label><textarea class="textarea w-full" id="rubric" bind:value={rubric} rows="3" placeholder={tr("Anything the AI or a co-teacher should know when marking")}></textarea></div>
		<CriteriaEditor bind:criteria />
		{#if type === 'ESSAY'}<div style="width:10rem"><label for="wl">{tr("Word limit (0 = none)")}</label><input class="input w-full" id="wl" type="number" min="0" bind:value={wordLimit} /></div>{/if}
	{/if}

	<details>
		<summary>{tr("Timing, marking and feedback")}</summary>
		<div class="auto-grid" style="margin-top:0.75rem">
			<div><label for="tl">{tr("Time limit (seconds)")}</label><input class="input w-full" id="tl" type="number" min="0" bind:value={timeLimit} placeholder={tr("Inherit from quiz")} /></div>
			<div><label for="ev">{tr("Marking")}</label>
				<select class="select w-full" id="ev" bind:value={evaluation}>
					<option value="">{tr("Default for the type")}</option>
					{#if !isInput(type) ? type !== 'ESSAY' : keyed}<option value="key">{tr("Answer key")}</option>{/if}
					{#if aiMarks(type)}<option value="llm">{tr("AI")}</option>{/if}
					{#if (!isInput(type) && type !== 'ESSAY') || keyed || isOpinion(type)}<option value="any">{tr("Any answer earns the marks")}</option>{/if}
					<option value="manual">{tr("Manual")}</option>
				</select></div>
			<div><label for="neg">{tr("Negative marks")}</label><input class="input w-full" id="neg" type="number" min="0" step="0.25" bind:value={negative} /></div>
			<div><label for="pc">{tr("Partial credit")}</label>
				<select class="select w-full" id="pc" value={partial === null ? '' : String(partial)} onchange={(e) => (partial = e.currentTarget.value === '' ? null : e.currentTarget.value === 'true')}>
					<option value="">{tr("Default for the type")}</option><option value="true">{tr("Yes")}</option><option value="false">{tr("No")}</option>
				</select></div>
		</div>
		<div class="auto-grid" style="margin-top:0.75rem">
			<div><label for="fbm">{tr("Feedback")}</label>
				<select class="select w-full" id="fbm" bind:value={feedbackMode}>
					<option value="">{tr("As the quiz")}</option><option value="none">{tr("None")}</option><option value="predefined">{tr("What I wrote below")}</option><option value="ai">{tr("Written by the AI")}</option><option value="both">{tr("Both")}</option>
				</select></div>
			<div><label for="guide">{tr("What AI feedback should do")}</label><textarea class="textarea w-full" id="guide" rows="2" maxlength="2000" bind:value={guidance} placeholder={tr("As the quiz")}></textarea></div>
		</div>
		<div class="auto-grid" style="margin-top:0.75rem">
			<div><label for="fc">{tr("Feedback when correct")}</label><RichTextEditor id="fc" label={tr("Feedback when correct")} bind:value={fbCorrect} {format} compact /></div>
			<div><label for="fi">{tr("Feedback when incorrect")}</label><RichTextEditor id="fi" label={tr("Feedback when incorrect")} bind:value={fbIncorrect} {format} compact /></div>
		</div>
	</details>

	{#if errorList.length}
		<div class="alert alert-soft alert-error"><ul style="margin:0;padding-left:1.2rem">{#each errorList as [k, v] (k)}<li>{k === '_' ? '' : k + ': '}{v}</li>{/each}</ul></div>
	{/if}
	<div class="row">
		<button class="btn btn-primary" disabled={saving}>{q ? tr("Save question") : tr("Add question")}</button>
		<button class="btn" type="button" onclick={oncancel}>{tr("Cancel")}</button>
	</div>
</form>

<style>
	.shared { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; }
	@media (min-width: 60rem) { .shared { grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr); align-items: start; } }
	.seen { padding: 1rem; border-radius: var(--radius-box); background: var(--color-base-200); border: 1px dashed var(--color-field); }
</style>
