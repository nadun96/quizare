import { describe, expect, it } from 'vitest';
import { batchLabel, countEmails, departmentsOf, placeLine, type University } from './org';

const tree: University[] = [{ id: 'u', name: 'Rajarata University', short_name: 'RUSL', faculties: [{ id: 'f', university_id: 'u', name: 'Management', departments: [{ id: 'd', faculty_id: 'f', name: 'IS', people: 3, batches: [{ id: 'b', department_id: 'd', name: 'Batch A', intake_year: 2023, students: 2, courses: 1 }] }] }] }];

describe('the institution (D-171)', () => {
	it('labels batches with their year once', () => {
		expect(batchLabel({ name: 'Batch A', intake_year: 2023 })).toBe('Batch A (2023)');
		expect(batchLabel({ name: '2023/24', intake_year: 2023 })).toBe('2023/24');
		expect(batchLabel({ name: 'Evening', intake_year: null })).toBe('Evening');
	});
	it('lists departments with where they are', () => {
		const d = departmentsOf(tree);
		expect(d).toHaveLength(1);
		expect(d[0].label).toBe('RUSL · Management · IS');
		expect(d[0].batches[0].id).toBe('b');
	});
	it('says where someone is and counts pasted emails', () => {
		expect(placeLine({ university: 'RUSL', faculty: 'Mgmt', department: 'IS', batch: '' })).toBe('RUSL · Mgmt · IS');
		expect(countEmails('a@x.lk\nb@x.lk, c@x.lk; not-an-email')).toBe(3);
	});
});
