// Matching questions in the editor (D-178): one line for each left item and
// its match, plus choices that match nothing. Several items may share a match.
import type { Choice } from './types';

export type Pair = { left: string; right: string };

/** The editor's lines from a saved question. */
export function pairsFrom(left: Choice[], right: Choice[], key: Record<string, string> | undefined): { pairs: Pair[]; extras: string[] } {
	const used = new Set(Object.values(key ?? {}));
	return {
		pairs: left.map((l) => ({ left: l.text, right: right.find((r) => r.id === key?.[l.id])?.text ?? '' })),
		extras: right.filter((r) => !used.has(r.id)).map((r) => r.text)
	};
}

/** What's saved: each match once, however many items share it, then the extra choices. */
export function pairsTo(pairs: Pair[], extras: string[]): { left: Choice[]; right: Choice[]; pairs: Record<string, string> } {
	const right: Choice[] = [];
	const idOf = (text: string) => {
		const same = (a: string) => a.trim().toLowerCase();
		let r = right.find((x) => same(x.text) === same(text));
		if (!r) right.push((r = { id: 'r' + (right.length + 1), text: text.trim() }));
		return r.id;
	};
	const key = Object.fromEntries(pairs.map((p, i) => ['l' + (i + 1), idOf(p.right)]));
	for (const e of extras) if (e.trim()) idOf(e);
	return { left: pairs.map((p, i) => ({ id: 'l' + (i + 1), text: p.left })), right, pairs: key };
}
