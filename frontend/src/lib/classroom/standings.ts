// Groups ranked over their assessments (D-195). The server sends what each
// group has in each one; these add them up for the screen being presented.
import { tr } from '$lib/i18n/i18n.svelte';
import { fmtPoints } from '$lib/poll/scoring';
import type { Rank } from '$lib/poll/types';

export type GroupScore = { group_id: string; score: number; max: number; pct: number };
export type StandingItem = { kind: 'offline' | 'presentation' | 'peer' | 'session' | 'poll'; id: string; title: string; at: string; live: boolean; marks: GroupScore[] };
export type StandingGroup = { id: string; name: string; color: number; figure?: string; members: number };
export type Standings = { classroom: string; purpose: string; groups: StandingGroup[]; items: StandingItem[] };

export const KIND: Record<StandingItem['kind'], string> = { offline: 'Assignment', presentation: 'Presentation', peer: 'Peer review', session: 'Quiz', poll: 'Poll' };

export const itemKey = (i: StandingItem) => i.kind + ':' + i.id;

const r2 = (n: number) => Math.round(n * 100) / 100;

/** Rows from the highest score, equal scores sharing a rank (1, 2, 2, 4). */
function ranked(rows: Omit<Rank, 'rank' | 'correct' | 'answered'>[]): Rank[] {
	const sorted = [...rows].sort((a, b) => b.score - a.score);
	const out: Rank[] = [];
	sorted.forEach((r, i) => out.push({ ...r, correct: 0, answered: 0, rank: i && r.score === sorted[i - 1].score ? out[i - 1].rank : i + 1 }));
	return out;
}

/** Those with a mark in them: the ones that can count. */
export const counted = (items: StandingItem[]) => items.filter((i) => i.marks.length);

/** Every group's average percentage over the assessments somebody has marks in.
 * One a group has nothing in counts as 0, unless only marked ones count. */
export function overall(s: Standings, items: StandingItem[], onlyMarked = false): Rank[] {
	const on = counted(items);
	return ranked(
		s.groups.map((g) => {
			const got = on.flatMap((i) => i.marks.filter((m) => m.group_id === g.id).map((m) => m.pct));
			const n = onlyMarked ? got.length : on.length;
			return { key: g.id, name: g.name, color: g.color, figure: g.figure, score: n ? r2(got.reduce((a, b) => a + b, 0) / n) : 0, detail: tr("{0} of {1} marked", [got.length, on.length]) };
		})
	);
}

/** The groups with a mark in one assessment. */
export function inItem(s: Standings, item: StandingItem): Rank[] {
	return ranked(
		s.groups.flatMap((g) => {
			const m = item.marks.find((x) => x.group_id === g.id);
			return m ? [{ key: g.id, name: g.name, color: g.color, figure: g.figure, score: m.pct, detail: `${fmtPoints(m.score)} / ${fmtPoints(m.max)}` }] : [];
		})
	);
}

/** Groups without a mark in it yet. */
export const waiting = (s: Standings, item: StandingItem) => s.groups.filter((g) => !item.marks.some((m) => m.group_id === g.id));

export type Moves = Record<string, number>;

/** How many places each group went up (or down, below 0) in the last change;
 * while nothing changes, the arrows stay. */
export function moves(before: Rank[], after: Rank[], old: Moves = {}): Moves {
	const was = new Map(before.map((r) => [r.key, r]));
	if (before.length === after.length && after.every((r) => was.get(r.key)?.rank === r.rank && was.get(r.key)?.score === r.score)) return old;
	const out: Moves = {};
	for (const r of after) {
		const b = was.get(r.key);
		if (b && b.rank !== r.rank) out[r.key] = b.rank - r.rank;
	}
	return out;
}

export const presentUrl = (classroomId: string, purpose = '') => `/t/classrooms/${classroomId}/groups/present` + (purpose ? `?purpose=${purpose}` : '');
