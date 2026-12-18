import { describe, expect, it } from 'vitest';
import { cleanCriteria, parseCriteria, totalMarks } from './criteria';

describe('rubric criteria (D-180)', () => {
	it('add up to the question’s marks', () => {
		expect(totalMarks([{ marks: 0.1 }, { marks: 0.2 }, { marks: 2 }])).toBe(2.3);
	});
	it('drop empty rows and keep ids', () => {
		expect(cleanCriteria([{ id: 'c2', name: ' Facts ', marks: 2 }, { id: '', name: '', marks: 1 }, { id: '', name: 'Style', marks: 1 }, { id: '', name: 'Length', marks: 1 }])).toEqual([
			{ id: 'c2', name: 'Facts', description: '', marks: 2 },
			{ id: 'c1', name: 'Style', description: '', marks: 1 },
			{ id: 'c3', name: 'Length', description: '', marks: 1 }
		]);
	});
	it('can be pasted as text or from a spreadsheet', () => {
		const r = parseCriteria('Facts | at least three | 4\nCriterion | Marks\nStyle\tclear sentences\t1,5\n\nSpelling | 1');
		expect(r.criteria.map((c) => [c.name, c.description, c.marks])).toEqual([['Facts', 'at least three', 4], ['Style', 'clear sentences', 1.5], ['Spelling', '', 1]]);
		expect(r.skipped).toEqual([2]);
	});
});
