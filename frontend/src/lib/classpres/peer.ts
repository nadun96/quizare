// Peer-reviewed presentations (D-174).
export type Criterion = { id: string; name: string; max: number };
export type PeerConfig = { criteria: Criterion[]; combine: 'sum' | 'average' | 'percent'; show_names: boolean; per_criterion: boolean; show_comments: boolean; release: 'immediate' | 'presented' | 'manual'; released_at: string | null };
export type PeerReview = { reviewer?: string; reviewer_id?: string; scores?: Record<string, number>; total: number; comment?: string; updated_at: string };
export type PeerResult = { submission_id: string; group_id: string; group: string; title: string; presented: boolean; reviews: PeerReview[]; count: number; mark: number; out_of: number };
export type PeerToReview = { submission_id: string; group: string; title: string; open: boolean; mine: PeerReview | null };
export type MyPeer = { config: PeerConfig; to_review: PeerToReview[]; mine: PeerResult[] };

export const COMBINES = [
	{ v: 'average', label: 'Average of the reviewers' },
	{ v: 'sum', label: 'Total of all reviewers' },
	{ v: 'percent', label: 'Average, as a percentage' }
] as const;

export const RELEASES = [
	{ v: 'presented', label: 'Once it has been presented' },
	{ v: 'immediate', label: 'Straight away' },
	{ v: 'manual', label: 'When I release them' }
] as const;

export const emptyPeer = (): PeerConfig => ({ criteria: [], combine: 'average', show_names: false, per_criterion: true, show_comments: true, release: 'presented', released_at: null });

/** The most marks one reviewer gives. */
export const maxTotal = (c: Pick<PeerConfig, 'criteria'>) => c.criteria.reduce((s, x) => s + (Number(x.max) || 0), 0);

/** "9 / 15" or "60 %": a peer mark as the teacher chose to combine it. */
export function peerMarkText(r: Pick<PeerResult, 'mark' | 'out_of' | 'count'>, combine: PeerConfig['combine']): string {
	if (!r.count) return '—';
	return combine === 'percent' ? `${r.mark} %` : `${r.mark} / ${r.out_of}`;
}

/** A new criterion id that isn't taken. */
export function newCriterionId(c: Criterion[]): string {
	let n = c.length + 1;
	while (c.some((x) => x.id === `c${n}`)) n++;
	return `c${n}`;
}
