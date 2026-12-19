<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Create or edit one poll question of any type, with a live preview that
	// uses the participant's real input (D-40).
	import { api, ApiError } from '../api';
	import RichTextEditor from '../richtext/RichTextEditor.svelte';
	import Icon from '../ui/Icon.svelte';
	import { toast } from '../ui/toast.svelte';
	import BodyFields from './BodyFields.svelte';
	import KeyEditor from './KeyEditor.svelte';
	import { TYPE_META, TYPES_BY_GROUP, withIds } from './meta';
	import PollInput from './PollInput.svelte';
	import { cleanKey, listedOrder, SCORABLE } from './scoring';
	import type { PollAnswer, PollBody, PollKey, PollQuestion, PollType } from './types';

	let { pollId, question = null, scoring = false, pacing = 'self', extra = {}, onsaved, oncancel }: {
		pollId: string;
		question?: PollQuestion | null;
		/** The poll scores answers: offer a key and points (D-42). */
		scoring?: boolean;
		pacing?: 'self' | 'presenter';
		/** Sent with a new question, e.g. live placement (V2-05). */
		extra?: Record<string, unknown>;
		onsaved: (q: PollQuestion) => void;
		oncancel: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	const initial = question;
	let type = $state<PollType | null>(initial?.type ?? null);
	let text = $state(initial?.text ?? '');
	let required = $state(initial?.required ?? false);
	let body = $state<PollBody>(withIds(structuredClone($state.snapshot(initial?.body) ?? {}) as PollBody));
	const format = initial?.body?.format ?? '';
	let errors = $state<Record<string, string>>({});
	let saving = $state(false);
	let previewValue = $state<PollAnswer>({});
	let key = $state<PollKey>(structuredClone($state.snapshot(initial?.key) ?? {}));
	let points = $state(initial?.points ?? 100);
	let timeLimit = $state<number | null>(initial?.time_limit_sec ?? null);

	// AI feedback as answers come in (D-182).
	let aiOn = $state(!!initial?.ai);
	let ai = $state({ guidance: initial?.ai?.guidance ?? '', rubric: initial?.ai?.rubric ?? '' });
	const media = $derived(type === 'FILE' || type === 'AUDIO' || type === 'VIDEO');
	let hasKey = $state<boolean | null>(null);
	$effect(() => {
		if (aiOn && hasKey === null) api.get<{ has_key: boolean }>('/api/teacher/polls/' + pollId + '/feedback').then((r) => (hasKey = r.has_key)).catch(() => {});
	});

	function choose(t: PollType) {
		type = t;
		key = {};
		body = withIds(TYPE_META[t].body());
		if (!text.trim()) text = TYPE_META[t].text;
		previewValue = {};
	}

	const blanks = $derived([...new Set([...text.matchAll(/\[\[(\d{1,2})\]\]/g)].map((m) => m[1]))]);
	const preview = $derived<PollQuestion | null>(type ? { id: 'preview', poll_id: pollId, position: 0, type, text: text || '…', required, body: { ...withIds($state.snapshot(body) as PollBody), format: 'markdown', blanks } } : null);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!type) return;
		saving = true;
		errors = {};
		const b = { ...$state.snapshot(body), format: 'markdown' } as PollBody;
		// Whole numbers are all the server takes here; an emptied box is its default.
		for (const k of ['max_choices', 'max_length', 'max_words', 'max_entries', 'max_mb', 'max_seconds'] as const) if (b[k] != null) b[k] = Math.round(Number(b[k]) || 0);
		const payload = {
			type, text, required, body: b,
			key: cleanKey(type, { ...withIds(b), blanks }, listedOrder(type, withIds(b), $state.snapshot(key) as PollKey)),
			points: Math.round(Number(points) || 0),
			time_limit_sec: pacing === 'presenter' && timeLimit ? Math.round(Number(timeLimit)) : null,
			ai: aiOn && !media ? { guidance: ai.guidance, rubric: ai.rubric } : null
		};
		try {
			const q = initial
				? await api.put<PollQuestion>('/api/teacher/poll-questions/' + initial.id, payload)
				: await api.post<PollQuestion>('/api/teacher/polls/' + pollId + '/questions', { ...payload, ...extra });
			toast(initial ? tr("Question saved") : tr("Question added"));
			onsaved(q);
		} catch (err) {
			errors = err instanceof ApiError ? (Object.keys(err.fields).length ? err.fields : { _: err.message }) : { _: 'Save failed' };
		} finally {
			saving = false;
		}
	}
	const errorList = $derived(Object.entries(errors));
</script>

{#if !type}
	<div class="vstack">
		<div class="flex items-center gap-2">
			<h2 class="m-0 text-lg">{tr("Choose a question type")}</h2>
			<span class="spacer"></span>
			<button type="button" class="btn btn-ghost btn-sm" onclick={oncancel}>{tr("Cancel")}</button>
		</div>
		{#each TYPES_BY_GROUP as g (g.group)}
			<section>
				<h3 class="small muted mb-2 mt-3 uppercase tracking-wide">{g.group}</h3>
				<div class="type-grid">
					{#each g.types as t (t)}
						<button type="button" class="type-card" onclick={() => choose(t)}>
							<span class="type-icon" aria-hidden="true"><Icon name={TYPE_META[t].icon} size={18} /></span>
							<span class="min-w-0 text-left">
								<span class="block font-semibold">{tr(TYPE_META[t].label)}</span>
								<span class="small muted block">{tr(TYPE_META[t].hint)}</span>
							</span>
						</button>
					{/each}
				</div>
			</section>
		{/each}
	</div>
{:else}
	<form class="editor" onsubmit={save}>
		<div class="vstack min-w-0">
			<div class="flex flex-wrap items-center gap-2">
				<span class="badge badge-soft badge-primary gap-1"><Icon name={TYPE_META[type].icon} size={13} />{tr(TYPE_META[type].label)}</span>
				{#if !initial}<button type="button" class="btn btn-ghost btn-xs" onclick={() => (type = null)}>{tr("Change type")}</button>{/if}
				<span class="spacer"></span>
				<label class="m-0 flex items-center gap-2 font-normal small"><input type="checkbox" class="toggle toggle-sm toggle-primary" bind:checked={required} /> {tr("Required")}</label>
			</div>
			<div>
				<label for="pq-text">{tr("Question")}</label>
				<RichTextEditor id="pq-text" label={tr("Question")} bind:value={text} {format} compact={false} blanks={type === 'BLANK_OPT' || type === 'BLANK_TEXT'} />
				{#if type === 'BLANK_OPT' || type === 'BLANK_TEXT'}<p class="small muted m-0 mt-1">{tr("Add blanks with")} <strong>{tr("+ Blank")}</strong> {tr("or by typing [[1]].")}</p>{/if}
			</div>

			<BodyFields {type} bind:body />

			{#if scoring || pacing === 'presenter'}
				<section class="scoring vstack" aria-label={tr("Scoring")}>
					{#if scoring && SCORABLE.has(type)}
						<KeyEditor {type} body={withIds($state.snapshot(body) as PollBody)} {blanks} bind:key />
					{:else if scoring}
						<p class="small muted m-0 flex items-center gap-1"><Icon name="info" size={14} />{tr("{0} answers are opinions, so they aren't scored.", [tr(TYPE_META[type].label)])}</p>
					{/if}
					<div class="flex flex-wrap gap-3">
						{#if scoring && SCORABLE.has(type)}
							<div class="w-32"><label for="pq-points">{tr("Points")}</label><input id="pq-points" class="input input-sm w-full" type="number" min="0" max="10000" step="10" bind:value={points} /></div>
						{/if}
						{#if pacing === 'presenter'}
							<div class="w-40"><label for="pq-limit">{tr("Time limit (seconds)")}</label><input id="pq-limit" class="input input-sm w-full" type="number" min="5" max="3600" placeholder={tr("none")} value={timeLimit ?? ''} oninput={(e) => (timeLimit = e.currentTarget.value === '' ? null : Number(e.currentTarget.value))} /></div>
						{/if}
					</div>
					{#if pacing === 'presenter'}<p class="small muted m-0">{tr("With a time limit, answers close when the countdown ends{0}.", [scoring ? tr(", and the speed bonus (if on) rewards quick right answers") : ''])}</p>{/if}
				</section>
			{/if}

			{#if !media}
				<section class="ai vstack" aria-label={tr("AI feedback")}>
					<label class="m-0 flex items-center gap-2 font-normal"><input type="checkbox" class="toggle toggle-sm toggle-primary" bind:checked={aiOn} /><span><strong>{tr("AI feedback")}</strong> <span class="small muted">{tr("Each participant gets feedback on their answer moments later, in turn.")}</span></span></label>
					{#if aiOn}
						{#if hasKey === false}<p class="alert alert-soft alert-warning small m-0">{tr("Feedback needs an AI key.")} <a class="link" href="/t/settings">{tr("Add one in Settings")}</a></p>{/if}
						<div><label for="pq-guide">{tr("What should the feedback do?")} <span class="muted font-normal">{tr("(optional)")}</span></label>
							<textarea id="pq-guide" class="textarea w-full" rows="2" maxlength="2000" bind:value={ai.guidance} placeholder={tr("e.g. One strength and one thing to improve, in Sinhala")}></textarea></div>
						<div><label for="pq-rubric">{tr("What does a good answer have?")} <span class="muted font-normal">{tr("(only the AI sees this)")}</span></label>
							<textarea id="pq-rubric" class="textarea w-full" rows="3" maxlength="5000" bind:value={ai.rubric} placeholder={tr("Names light, water and carbon dioxide, and says what each does")}></textarea></div>
						{#if scoring && SCORABLE.has(type)}<p class="small muted m-0">{tr("Feedback would give the right answer away, so participants see it when the right answer is shown.")}</p>{/if}
					{/if}
				</section>
			{/if}

			{#if errorList.length}
				<div class="alert alert-soft alert-error small" role="alert"><Icon name="alert" /><ul class="m-0 pl-4">{#each errorList as [k, v] (k)}<li>{k === '_' ? '' : k.replace('body.', '') + ': '}{v}</li>{/each}</ul></div>
			{/if}
			<div class="flex gap-2">
				<button class="btn btn-primary" disabled={saving}>{#if saving}<span class="loading loading-spinner loading-sm"></span>{/if}{initial ? tr("Save question") : tr("Add question")}</button>
				<button type="button" class="btn" onclick={oncancel}>{tr("Cancel")}</button>
			</div>
		</div>
		<aside class="preview" aria-label={tr("Preview")}>
			<p class="small muted m-0 mb-2 flex items-center gap-1"><Icon name="eye" size={14} />{tr("What participants see")}</p>
			{#if preview}
				{#key type}
					<PollInput question={preview} value={previewValue} onchange={(a) => (previewValue = a)} upload={async () => { toast('Uploads work once the poll is open', 'info'); }} />
				{/key}
			{/if}
		</aside>
	</form>
{/if}

<style>
	.type-grid { display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr)); }
	.type-card { display: flex; gap: 0.75rem; align-items: flex-start; padding: 0.75rem; border-radius: var(--radius-box); border: 1px solid var(--color-base-300); background: var(--color-base-100); cursor: pointer; transition: border-color var(--motion-fast), transform var(--motion-fast) var(--ease-out), box-shadow var(--motion-fast); }
	.type-card:hover { border-color: color-mix(in oklab, var(--color-primary) 50%, var(--color-base-300)); transform: translateY(-1px); box-shadow: 0 6px 16px -10px color-mix(in oklab, var(--color-base-content) 40%, transparent); }
	.type-icon { width: 2.25rem; height: 2.25rem; flex: none; display: grid; place-items: center; border-radius: 0.6rem; background: color-mix(in oklab, var(--color-primary) 12%, transparent); color: var(--color-primary); }
	.editor { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1.25rem; }
	@media (min-width: 1024px) { .editor { grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr); align-items: start; } .preview { position: sticky; top: 5rem; } }
	.scoring { padding: 0.9rem 1rem; border-radius: var(--radius-box); border: 1px solid color-mix(in oklab, var(--color-success) 35%, var(--color-base-300)); background: color-mix(in oklab, var(--color-success) 5%, var(--color-base-100)); }
	.ai { padding: 0.9rem 1rem; border-radius: var(--radius-box); border: 1px solid color-mix(in oklab, var(--color-info) 35%, var(--color-base-300)); background: color-mix(in oklab, var(--color-info) 5%, var(--color-base-100)); }
	.preview { padding: 1rem; border-radius: var(--radius-box); background: var(--color-base-200); border: 1px dashed var(--color-field); }
</style>
