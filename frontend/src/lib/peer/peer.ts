import { localeTag, tr } from '$lib/i18n/i18n.svelte';
import type { Criterion, PeerReview } from '$lib/classpres/peer';
// Peer review of any activity (D-207): classmates mark a whole piece of work
// (a quiz session attempt, a tutorial run, an offline assignment) on the
// teacher's criteria.

export type { Criterion, PeerReview };
export type PeerKind = 'session' | 'tutorial' | 'offline' | 'poll' | 'presentation';
export type PeerForm = 'work' | 'answers' | 'contribution';
export type PeerQuestion = { id: string; text: string; type: string; marks: number; criteria: Criterion[] };
export type Round = {
	id: string;
	kind: PeerKind;
	item_id: string;
	form: PeerForm;
	title: string;
	questions: string[];
	criteria: Criterion[];
	combine: 'sum' | 'average' | 'percent';
	show_names: boolean;
	per_criterion: boolean;
	show_comments: boolean;
	release: 'immediate' | 'closed' | 'manual';
	released_at: string | null;
	reviews_each: number;
	reviewers: 'takers' | 'course';
	opens_at: string | null;
	closes_at: string | null;
	counts: 'feedback' | 'separate' | 'blend';
	allocated_at: string | null;
	blend_weight: number;
	self_rating: boolean;
	factor_min: number;
	factor_max: number;
};
export type TeacherReview = PeerReview & { id: string; excluded?: boolean };
export type RoundTarget = { target_id: string; label: string; reviews: TeacherReview[]; count: number; mark: number; out_of: number };
export type RoundReviewer = { id: string; name: string; done: number; owed: number };
export type RoundView = { round: Round; targets: RoundTarget[]; reviewers: RoundReviewer[]; questions: PeerQuestion[] };

export type MyRound = {
	round: { id: string; kind: PeerKind; form?: PeerForm; title: string; criteria: Criterion[]; opens_at: string | null; closes_at: string | null; open: boolean; classroom_id: string };
	to_review: { target_id: string; label: string; done: boolean; mine: PeerReview | null }[];
	received: { released: boolean; count: number; mark: number; out_of: number; reviews: (PeerReview & { about?: string })[] } | null;
};
export type TargetWork = { target_id: string; label: string; answers: { question: { id: string; type: string; text: string; body: unknown }; response: unknown }[]; mine: PeerReview | null };

export const blankRound = (kind: PeerKind, item: string): Round => ({
	id: '', kind, item_id: item, form: 'work', title: '', questions: [], criteria: [], combine: 'average', show_names: false, per_criterion: true, show_comments: true,
	release: 'closed', released_at: null, reviews_each: 3, reviewers: 'takers', opens_at: null, closes_at: null, counts: 'feedback', allocated_at: null,
	blend_weight: 0.3, self_rating: false, factor_min: 0.5, factor_max: 1.5
});

export const ROUND_RELEASES = [
	{ v: 'closed', label: 'When the review closes' },
	{ v: 'immediate', label: 'Straight away' },
	{ v: 'manual', label: 'When I release them' }
] as const;

export const COUNTS = [
	{ v: 'feedback', label: 'Feedback only: no mark changes' },
	{ v: 'separate', label: 'A mark of its own in Results' },
	{ v: 'blend', label: 'Blended into the activity’s mark' }
] as const;

/** The forms of peer review an activity offers. */
export function formsFor(kind: PeerKind, group = false): PeerForm[] {
	if (kind === 'presentation') return ['contribution'];
	if (kind === 'offline') return group ? ['work', 'contribution'] : ['work'];
	return ['work', 'answers'];
}

/** "The mark is 70% yours, 30% classmates'" or, for contribution, how members' shares move. */
export function blendText(r: Pick<Round, 'form' | 'counts' | 'blend_weight' | 'factor_min' | 'factor_max'>): string {
	if (r.counts !== 'blend') return '';
	if (r.form === 'contribution') return tr("Each member’s mark is the group’s mark × their rating ÷ the group’s average rating, kept between ×{0} and ×{1}", [r.factor_min, r.factor_max]);
	const w = Math.round((Number(r.blend_weight) || 0) * 100);
	return tr("The mark counts {0}% yours and {1}% classmates’", [100 - w, w]);
}

type Dates = Pick<Round, 'criteria' | 'opens_at' | 'closes_at'>;

/** off (no criteria), waiting (opens later), open or closed. */
export function peerState(r: Dates, now = new Date()): 'off' | 'waiting' | 'open' | 'closed' {
	if (!r.criteria.length) return 'off';
	if (r.opens_at && new Date(r.opens_at) > now) return 'waiting';
	if (r.closes_at && !(new Date(r.closes_at) > now)) return 'closed';
	return 'open';
}

const when = (iso: string) => new Date(iso).toLocaleString(localeTag(), { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

/** "Open until 24 Dec, 10:00", "Opens … · closes …", "Closed …"; '' with no criteria. */
export function windowLine(r: Dates, now = new Date()): string {
	switch (peerState(r, now)) {
		case 'off':
			return '';
		case 'waiting':
			return r.closes_at ? tr("Opens {0} · closes {1}", [when(r.opens_at!), when(r.closes_at)]) : tr("Opens {0}", [when(r.opens_at!)]);
		case 'closed':
			return tr("Closed {0}", [when(r.closes_at!)]);
	}
	return r.closes_at ? tr("Open until {0}", [when(r.closes_at)]) : tr("Open, no closing time");
}

/** The body of PUT /api/teacher/peer-review: only what the teacher sets, numbers as numbers. */
export function roundInput(r: Round, form: PeerForm) {
	return {
		criteria: r.criteria.map((c) => ({ ...c, max: Number(c.max) || 0 })),
		combine: r.combine,
		show_names: r.show_names,
		per_criterion: r.per_criterion,
		show_comments: r.show_comments,
		release: r.release,
		released_at: r.released_at,
		reviews_each: form === 'contribution' ? 0 : Number(r.reviews_each) || 0,
		reviewers: r.reviewers,
		opens_at: r.opens_at,
		closes_at: r.closes_at,
		counts: r.counts,
		questions: r.questions,
		blend_weight: Number(r.blend_weight) || 0,
		self_rating: r.self_rating,
		factor_min: Number(r.factor_min),
		factor_max: Number(r.factor_max)
	};
}

/** What is wrong with the settings, or ''. */
export function roundProblem(r: Round): string {
	if (r.criteria.some((c) => !c.name.trim())) return tr("Give every criterion a name");
	if (r.criteria.some((c) => !(Number(c.max) > 0))) return tr("Each criterion is out of more than 0");
	if (r.release === 'closed' && !r.closes_at) return tr("Choose when it closes, so reviews can be shown then");
	if (r.opens_at && r.closes_at && !(new Date(r.closes_at) > new Date(r.opens_at))) return tr("It must close after it opens");
	return '';
}

/** "5 of 6 reviews given". */
export function progressText(list: RoundReviewer[]): string {
	if (!list.length) return tr("Nobody to review yet");
	const done = list.reduce((s, r) => s + Math.min(r.done, r.owed), 0);
	const owed = list.reduce((s, r) => s + r.owed, 0);
	return tr("{0} of {1} reviews given", [done, owed]);
}

/** The marks to offer as buttons (0 to max) when max is a small whole number; else null. */
export function markPicks(max: number): number[] | null {
	if (!Number.isInteger(max) || max > 10) return null;
	return Array.from({ length: max + 1 }, (_, i) => i);
}

/** The criteria to start an answer review from: the question's rubric, else one criterion of its marks (5 when it has none). */
export function criteriaFor(q: PeerQuestion): Criterion[] {
	if (q.criteria.length) return q.criteria.map((c) => ({ ...c }));
	return [{ id: 'c1', name: tr("Answer"), max: q.marks > 0 ? q.marks : 5 }];
}

/** A poll answer as words: its text, its chosen options' text, or a number. */
export function pollAnswerText(body: unknown, value: unknown): string {
	if (value == null) return '';
	if (typeof value === 'string' || typeof value === 'number') return String(value);
	const v = value as { text?: string; selected?: string[]; value?: unknown; words?: string[] };
	const opts = ((body as { options?: { id: string; text: string }[] })?.options ?? []);
	if (v.text) return v.text;
	if (v.selected) return v.selected.map((id) => opts.find((o) => o.id === id)?.text ?? id).join(', ');
	if (v.words) return v.words.join(', ');
	if (v.value != null) return String(v.value);
	return JSON.stringify(value);
}
