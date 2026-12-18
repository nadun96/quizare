import { tr } from './i18n/i18n.svelte';
import { describeKey as inputKey } from './poll/scoring';
import type { PollAnswer, PollBody, PollType } from './poll/types';
import { isInput, type Body, type Key, type QType, type Response } from './types';

const names = (b: Body) => Object.fromEntries([...(b.options ?? []), ...(b.left ?? []), ...(b.right ?? []), ...(b.zones ?? [])].map((c) => [c.id, c.text]));

const word = (cs: { id: string; text: string }[] | undefined, id: string) => cs?.find((c) => c.id === id)?.text ?? id;

/** An answer to one of the types shared with polls, in words (as the server's Describe). */
export function describeInput(type: PollType, b: PollBody, a: PollAnswer | undefined): string {
	if (!a) return '';
	switch (type) {
		case 'SHORT_TEXT':
		case 'CODE':
			return a.text ?? '';
		case 'NUMBER':
		case 'SLIDER':
			return a.number == null ? '' : a.number + (b.unit ? ' ' + b.unit : '');
		case 'RATING':
			return a.number == null ? '' : a.number + ' / ' + (b.points ?? 5);
		case 'DATE':
			return a.date ?? '';
		case 'TIME':
			return a.time ?? '';
		case 'WORD_CLOUD':
			return (a.words ?? []).join(', ');
		case 'LIKERT':
			return (b.rows ?? []).filter((r) => a.rows?.[r.id]).map((r) => r.text + ': ' + (b.scale?.[Number(a.rows![r.id]) - 1] ?? a.rows![r.id])).join('\n');
		case 'MATRIX':
			return (b.rows ?? [])
				.map((r) => {
					if (b.mode === 'text') {
						const cells = (b.columns ?? []).filter((c) => a.cells?.[r.id + '|' + c.id]).map((c) => c.text + ' = ' + a.cells![r.id + '|' + c.id]);
						return cells.length ? r.text + ': ' + cells.join(', ') : '';
					}
					const ids = b.mode === 'multi' ? (a.multi?.[r.id] ?? []) : a.rows?.[r.id] ? [a.rows[r.id]] : [];
					return ids.length ? r.text + ': ' + ids.map((id) => word(b.columns, id)).join(', ') : '';
				})
				.filter(Boolean)
				.join('\n');
		case 'FILE':
		case 'AUDIO':
		case 'VIDEO':
			return a.file?.name ?? '';
	}
	return '';
}

/** Human-readable form of a student's response. */
export function describeResponse(type: QType, body: Body, r: Response | null | undefined): string {
	if (!r) return '—';
	if (isInput(type)) return describeInput(type, body.input ?? {}, r.input) || '—';
	const n = names(body);
	switch (type) {
		case 'SINGLE':
		case 'MULTI':
			return (r.selected ?? []).map((id) => n[id]).join(', ') || '—';
		case 'MATCH':
			return Object.entries(r.pairs ?? {}).map(([l, rt]) => `${n[l]} → ${n[rt]}`).join('; ') || '—';
		case 'BLANK_OPT':
		case 'BLANK_TEXT':
			return (body.blanks ?? []).map((b) => `[${b}] ${n[r.blanks?.[b] ?? ''] ?? r.blanks?.[b] ?? '—'}`).join('  ');
		case 'DRAG':
			if (body.zones?.length) return Object.entries(r.pairs ?? {}).map(([i, z]) => `${n[i]} → ${n[z]}`).join('; ') || '—';
			return (r.order ?? []).map((id) => n[id]).join(' → ') || '—';
		case 'ESSAY':
			return r.text || '—';
	}
	return '—';
}

/** Human-readable form of the answer key. */
export function describeKey(type: QType, body: Body, k: Key | null | undefined): string {
	if (!k) return '';
	if (k.any) return tr("Any answer earns the marks");
	if (isInput(type)) return k.input ? inputKey({ type, body: body.input ?? {} } as never, k.input) : (k.model_answer ?? '');
	const n = names(body);
	switch (type) {
		case 'SINGLE':
		case 'MULTI':
			return (k.correct ?? []).map((id) => n[id]).join(', ');
		case 'MATCH':
			return Object.entries(k.pairs ?? {}).map(([l, r]) => `${n[l]} → ${n[r]}`).join('; ');
		case 'BLANK_OPT':
			return (body.blanks ?? []).map((b) => `[${b}] ${n[k.blanks?.[b]?.[0] ?? '']}`).join('  ');
		case 'BLANK_TEXT':
			return (body.blanks ?? []).map((b) => `[${b}] ${(k.blanks?.[b] ?? []).join(' / ')}`).join('  ');
		case 'DRAG':
			if (body.zones?.length) return Object.entries(k.pairs ?? {}).map(([i, z]) => `${n[i]} → ${n[z]}`).join('; ');
			return (k.order ?? []).map((id) => n[id]).join(' → ');
		case 'ESSAY':
			return k.model_answer ?? '';
	}
	return '';
}
