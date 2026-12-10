import { describe, expect, it } from 'vitest';
import { en } from './en';
import { DICTS, LOCALES, fill, i18n, t, tn, tr } from './i18n.svelte';

const placeholders = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();

describe('languages (D-109)', () => {
	it('translates every key, keeping its placeholders', () => {
		for (const l of LOCALES) {
			for (const k of Object.keys(en) as (keyof typeof en)[]) {
				const s = DICTS[l.id][k];
				expect(s, `${l.id}: ${k} is missing`).toBeTruthy();
				expect(placeholders(s!), `${l.id}: ${k} placeholders`).toEqual(placeholders(en[k]));
			}
		}
	});

	it('switches language and fills placeholders', () => {
		i18n.set('si');
		expect(t('nav.dashboard')).toBe('උපකරණ පුවරුව');
		expect(document.documentElement.lang).toBe('si');
		i18n.set('ta');
		expect(t('pager.page', { page: 2, pages: 5 })).toBe('பக்கம் 2 / 5');
		i18n.set('en');
		expect(tn('ins.students', 1)).toBe('1 student');
		expect(tn('ins.students', 3)).toBe('3 students');
		expect(fill('{a} and {b}', { a: 1 })).toBe('1 and {b}');
		expect(i18n.tag).toBe('en-LK');
	});
});

describe('phrases (D-157)', () => {
	it('falls back to the English, filling placeholders', () => {
		i18n.set('en');
		expect(tr('Showing {0} of {1}', [1, 3])).toBe('Showing 1 of 3');
		expect(tr('Save')).toBe('Save');
		expect(tr(undefined)).toBe('');
		expect(tr(null)).toBe('');
	});
	it('uses a translation, which may reorder the placeholders', () => {
		i18n.phrases = { 'Showing {0} of {1}': '{1} න් {0} ක්', Save: 'සුරකින්න' };
		expect(tr('Showing {0} of {1}', [1, 3])).toBe('3 න් 1 ක්');
		expect(tr('Save')).toBe('සුරකින්න');
		expect(tr('Not translated yet')).toBe('Not translated yet');
		i18n.phrases = {};
	});
});

import { courseWords } from './i18n.svelte';

describe('classrooms are courses (D-172)', () => {
	it('says course for classroom, keeping the product name', () => {
		expect(courseWords('Your classrooms')).toBe('Your courses');
		expect(courseWords('Classroom')).toBe('Course');
		expect(courseWords('the classroom’s students')).toBe('the course’s students');
		expect(courseWords('Welcome to Classroom Quiz, your classroom')).toBe('Welcome to Classroom Quiz, your course');
		expect(courseWords('classroom_id')).toBe('classroom_id');
	});
});
