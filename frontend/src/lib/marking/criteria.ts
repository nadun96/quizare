// Rubrics as separately marked criteria (D-180).
import type { Criterion } from '../types';

const round = (n: number) => Math.round(n * 100) / 100;

/** What the criteria add up to: the question's marks. */
export const totalMarks = (cs: { marks: number }[]) => round(cs.reduce((n, c) => n + (Number(c.marks) || 0), 0));

/** Rows to save: those left empty are dropped, and each gets an id. */
export function cleanCriteria(cs: Criterion[]): Criterion[] {
	const kept = cs.filter((c) => c.name.trim() || c.description?.trim());
	const used = new Set(kept.map((c) => c.id).filter(Boolean));
	let n = 1;
	return kept.map((c) => {
		let id = c.id;
		if (!id) {
			while (used.has('c' + n)) n++;
			id = 'c' + n;
			used.add(id);
		}
		return { id, name: c.name.trim(), description: c.description?.trim() ?? '', marks: round(Number(c.marks) || 0) };
	});
}

/**
 * Criteria from pasted text, one per line: "Name | what earns the marks | marks".
 * Tabs work too, so cells copied from a spreadsheet can be pasted. Lines
 * without marks are skipped and reported by number.
 */
export function parseCriteria(text: string): { criteria: Criterion[]; skipped: number[] } {
	const criteria: Criterion[] = [];
	const skipped: number[] = [];
	text.split(/\r?\n/).forEach((line, i) => {
		if (!line.trim()) return;
		const cells = line.split(line.includes('\t') ? '\t' : '|').map((c) => c.trim());
		const at = cells.findIndex((c, j) => j > 0 && /^\d+([.,]\d+)?$/.test(c));
		if (at < 1 || !cells[0] || Number(cells[at].replace(',', '.')) <= 0) return void skipped.push(i + 1);
		criteria.push({ id: '', name: cells[0].slice(0, 120), description: cells.filter((_, j) => j > 0 && j !== at).join(' ').trim().slice(0, 1000), marks: round(Number(cells[at].replace(',', '.'))) });
	});
	return { criteria, skipped };
}
