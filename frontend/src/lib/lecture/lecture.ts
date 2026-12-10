// A lecture presentation's polls and whiteboards (D-176): the whole class
// together, each student on their own, or in the course's groups.
import type { PollSettings } from '../poll/types';

export type LectureMode = 'class' | 'individual' | 'groups';

export const MODES: { v: LectureMode; label: string; hint: string }[] = [
	{ v: 'class', label: 'Whole class', hint: 'You move through the questions on the screen; everyone answers together.' },
	{ v: 'individual', label: 'Individually', hint: 'Each student goes through it at their own pace.' },
	{ v: 'groups', label: 'In groups', hint: 'Students work in the course’s groups; each group gets one result.' }
];

/** A poll's settings for how the class takes part. */
export function settingsFor(mode: LectureMode): Partial<PollSettings> {
	const base = { identity: 'identified', audience: 'classroom', allow_edit: true } as const;
	if (mode === 'class') return { ...base, pacing: 'presenter', show_results: 'presenter', groups: 'off' };
	if (mode === 'groups') return { ...base, pacing: 'self', show_results: 'after_answer', groups: 'categories', group_acceptance: 'all', group_calc: 'average' };
	return { ...base, pacing: 'self', show_results: 'after_answer', groups: 'off' };
}

/** How a poll takes part, from its settings. */
export const modeOf = (p: Pick<PollSettings, 'groups' | 'pacing'>): LectureMode => (p.groups !== 'off' ? 'groups' : p.pacing === 'presenter' ? 'class' : 'individual');
