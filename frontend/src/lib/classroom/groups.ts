// A classroom's groups (D-158): its categories with leaders, assistant
// leaders, a public name the leader chooses, and students choosing their own
// while the teacher allows it.

import type { GroupSet, MySet } from './groupsets';

export type Role = 'member' | 'leader' | 'assistant';

export type GroupPerson = { enrolment_id?: string; user_id: string; name: string; student_number?: string | null; role: Role; self_joined?: boolean; gender?: string };

export type ClassGroup = { id: string; classroom_id: string; name: string; color: number; position: number; members: number; public_name: string | null; people: GroupPerson[]; set_id?: string };

export type GroupPolicy = { self_join: boolean; opens_at: string | null; closes_at: string | null; max_per_student: number; max_size: number | null; open: boolean };

export type GroupsView = { groups: ClassGroup[]; policy: GroupPolicy; students: GroupPerson[]; sets: GroupSet[] };

export type MyGroup = {
	id: string;
	name: string;
	teacher_name: string;
	public_name: string | null;
	color: number;
	size: number;
	mine: boolean;
	role?: Role;
	self_joined?: boolean;
	full: boolean;
	members?: GroupPerson[];
	set_id?: string; // made for an assessment (D-187)
};

export type MyGroupsView = { groups: MyGroup[]; policy: GroupPolicy; chosen: number; sets?: MySet[] };

export const ROLES: { v: Role; label: string }[] = [
	{ v: 'member', label: 'Member' },
	{ v: 'leader', label: 'Leader' },
	{ v: 'assistant', label: 'Assistant leader' }
];

/** Leaders first, then assistants, then members, each by name. */
export function byRole(people: GroupPerson[]): GroupPerson[] {
	const rank = (r: Role) => (r === 'leader' ? 0 : r === 'assistant' ? 1 : 2);
	return [...people].sort((a, b) => rank(a.role) - rank(b.role) || a.name.localeCompare(b.name));
}

type Named = Pick<GroupPerson, 'name' | 'student_number'>;
const low = (s: string | null | undefined) => (s ?? '').toLowerCase().replace(/\s+/g, ' ').trim();

/**
 * The students matching a search (D-191): every word of it somewhere in the
 * name or student ID, in any order. Those whose ID or name starts with it
 * come first, then those with a word that does; otherwise the given order.
 */
export function findStudents<T extends Named>(students: T[], q: string): T[] {
	const text = low(q);
	if (!text) return students;
	const words = text.split(' ');
	const rank = (s: T) => {
		const name = low(s.name), num = low(s.student_number);
		if (!words.every((w) => name.includes(w) || num.includes(w))) return -1;
		if (num === text || name === text) return 0;
		if (name.startsWith(text) || num.startsWith(text)) return 1;
		return words.every((w) => name.split(' ').some((n) => n.startsWith(w))) ? 2 : 3;
	};
	return students
		.map((s) => ({ s, r: rank(s) }))
		.filter((x) => x.r >= 0)
		.sort((x, y) => x.r - y.r)
		.map((x) => x.s);
}

/**
 * The students named in a pasted list (D-164): split by new lines, commas or
 * semicolons. Tabs are columns of one row (from a spreadsheet), so one
 * matching column is enough. An entry with no match, or several, is missing.
 */
export function pastedStudents<T extends Named>(students: T[], text: string): { found: T[]; missing: string[] } {
	const one = (entry: string) => {
		const e = low(entry);
		const exact = students.filter((s) => low(s.student_number) === e);
		if (exact.length === 1) return exact[0];
		const named = students.filter((s) => low(s.name) === e);
		if (named.length) return named.length === 1 ? named[0] : undefined;
		const some = findStudents(students, entry);
		return some.length === 1 ? some[0] : undefined;
	};
	const found = new Set<T>();
	const missing: string[] = [];
	for (const row of text.split(/[\n\r,;]+/)) {
		const cells = row.split('\t').map((c) => c.trim()).filter(Boolean);
		if (!cells.length) continue;
		const hit = cells.map(one).find(Boolean);
		if (hit) found.add(hit);
		else missing.push(cells.join(' '));
	}
	return { found: [...found], missing };
}

/** The students in none of these groups. */
export function ungrouped(students: GroupPerson[], groups: ClassGroup[]): GroupPerson[] {
	const placed = new Set(groups.flatMap((g) => g.people.map((p) => p.user_id)));
	return students.filter((s) => !placed.has(s.user_id));
}

/**
 * Shares students out among groups, each to the smallest group at the time
 * (ties to the first), in a random order, so the groups end up even. Returns
 * group id → the students to add.
 */
export function shareOut(groups: { id: string; size: number }[], students: string[], random: () => number = Math.random): Map<string, string[]> {
	const out = new Map<string, string[]>(groups.map((g) => [g.id, []]));
	if (!groups.length) return out;
	const sizes = groups.map((g) => g.size);
	const order = [...students];
	for (let i = order.length - 1; i > 0; i--) {
		const j = Math.floor(random() * (i + 1));
		[order[i], order[j]] = [order[j], order[i]];
	}
	for (const s of order) {
		let at = 0;
		for (let i = 1; i < sizes.length; i++) if (sizes[i] < sizes[at]) at = i;
		sizes[at]++;
		out.get(groups[at].id)!.push(s);
	}
	return out;
}

/** What students are told about choosing: whether they may now, and until when. */
export function policyState(p: GroupPolicy, now = new Date()): 'off' | 'soon' | 'open' | 'closed' {
	if (!p.self_join) return 'off';
	if (p.open) return 'open';
	if (p.opens_at && new Date(p.opens_at) > now) return 'soon';
	return 'closed';
}

/** Whether a student may choose this group now, and if not, why. */
export function joinBlock(g: MyGroup, v: MyGroupsView): '' | 'closed' | 'full' | 'limit' | 'in' {
	if (g.mine) return 'in';
	if (!v.policy.open) return 'closed';
	if (g.full) return 'full';
	if (v.chosen >= v.policy.max_per_student) return 'limit';
	return '';
}
