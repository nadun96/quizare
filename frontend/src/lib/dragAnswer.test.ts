// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { holdsAnswer, homing, orderFor, pairsFor, rowIds } from './dragAnswer';
import { pairsFrom, pairsTo } from './matchPairs';
import { cleanKey, listedOrder } from './poll/scoring';

const c = (p: string, ...xs: string[]) => xs.map((text, i) => ({ id: p + (i + 1), text }));

describe('drag answers (D-178)', () => {
	it('keeps the order in step with the question', () => {
		expect(orderFor(['a', 'b', 'c'], undefined)).toEqual(['a', 'b', 'c']);
		expect(orderFor(['a', 'b', 'c'], ['c', 'gone', 'a'])).toEqual(['c', 'a', 'b']);
		expect(orderFor(['a', 'b'], ['b', 'b', 'a'])).toEqual(['b', 'a']);
	});
	it('drops pairs whose sides are gone', () => {
		expect(pairsFor(['l1'], ['r1'], { l1: 'r1', l2: 'r1' })).toEqual({ l1: 'r1' });
		expect(pairsFor(['l1'], ['r1'], undefined)).toBeUndefined();
	});
	it('knows an answer that was cleared', () => {
		expect(holdsAnswer({ pairs: {} })).toBe(false);
		expect(holdsAnswer({ blanks: { 1: ' ' } })).toBe(false);
		expect(holdsAnswer({ order: ['a'] })).toBe(true);
		expect(holdsAnswer({ pairs: { l1: 'r1' } })).toBe(true);
	});
	it('puts a dragged element back where it came from', () => {
		document.body.innerHTML = '<div id="a"><i id="x"></i><i id="y"></i></div><div id="b"></div>';
		const [a, b, x, y] = ['a', 'b', 'x', 'y'].map((id) => document.getElementById(id)!);
		const home = homing();
		home.start(x);
		b.append(x);
		home.back(x);
		expect([...a.children].map((e) => e.id)).toEqual(['x', 'y']);
		home.start(y); // the last one
		b.append(y);
		home.back(y);
		expect([...a.children].map((e) => e.id)).toEqual(['x', 'y']);
		expect(b.children.length).toBe(0);
	});
});

describe('matching questions in the editor (D-178)', () => {
	it('keeps shared matches and extra choices', () => {
		const left = c('l', 'Cat', 'Dog', 'Fern'), right = c('r', 'Animal', 'Plant', 'Rock');
		const key = { l1: 'r1', l2: 'r1', l3: 'r2' };
		const e = pairsFrom(left, right, key);
		expect(e.extras).toEqual(['Rock']);
		expect(pairsTo(e.pairs, e.extras)).toEqual({ left, right, pairs: key });
	});
	it('takes the same text once and drops empty extras', () => {
		const m = pairsTo([{ left: 'a', right: 'X' }, { left: 'b', right: ' x ' }, { left: 'c', right: 'Y' }], ['', 'y']);
		expect(m.right.map((r) => r.text)).toEqual(['X', 'Y']);
		expect(m.pairs).toEqual({ l1: 'r1', l2: 'r1', l3: 'r2' });
	});
});

describe('a ranking’s key (D-178)', () => {
	it('is the order listed, wherever items were moved', () => {
		const body = { options: [{ id: 'o2', text: 'B' }, { id: 'o1', text: 'A' }, { id: 'o3', text: 'C' }] };
		expect(cleanKey('DRAG', body, listedOrder('DRAG', body, { order: ['o1', 'o2'] }))).toEqual({ order: ['o2', 'o1', 'o3'] });
		expect(listedOrder('DRAG', body, {})).toEqual({});
	});
});

describe('errors (D-178)', () => {
	it('say what is wrong rather than “validation failed”', () => {
		expect(new ApiError(422, 'validation_failed', 'validation failed', { response: 'choose one option' }).message).toBe('choose one option');
		expect(new ApiError(422, 'validation_failed', 'validation failed').message).toBe('validation failed');
		expect(new ApiError(409, 'conflict', 'close it first', { x: 'y' }).message).toBe('close it first');
	});
});

describe('moving a question in a quiz (D-178)', () => {
	it('lists only the questions, not items inside an open one', () => {
		const list = document.createElement('div');
		list.innerHTML = '<div data-id="q2"><span data-id="o1"></span><span data-id="o2"></span></div><p>note</p><div data-id="q1"></div>';
		expect(rowIds(list)).toEqual(['q2', 'q1']);
	});
});
