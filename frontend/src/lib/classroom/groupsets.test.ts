import { describe, expect, it } from 'vitest';
import { emptySet, forTopic, phaseText, setBody, suggested, todo, type MySet } from './groupsets';

const mine = (more: Partial<MySet>): MySet => ({ id: 's', name: 'Trip', classroom_id: 'c', classroom: 'C', phase: 'joining', join_until: null, leaders: 'vote', lead_until: null, max_size: null, group_id: null, vote: null, ...more });

describe('groups for an assessment (D-187)', () => {
	it('sends times only where they mean something', () => {
		expect(setBody(emptySet('Trip'))).toEqual({ name: 'Trip', count: 4, max_size: null, forming: 'join', balance: true, join_minutes: 1440, leaders: 'vote', lead_minutes: 1440 });
		expect(setBody({ ...emptySet('Trip'), forming: 'random', leaders: 'random' })).toMatchObject({ join_minutes: null, lead_minutes: null });
		expect(setBody({ ...emptySet('Trip'), join_minutes: 0, leaders: 'teacher', lead_minutes: 0 })).toMatchObject({ join_minutes: null, lead_minutes: null });
		expect(setBody({ ...emptySet('Lab'), forming: 'manual', count: 0 })).toEqual({ name: 'Lab', forming: 'manual', count: 0 });
		expect(setBody({ ...emptySet('Lab'), forming: 'copy', copy_of: 'a' }, ['t'])).toEqual({ name: 'Lab', forming: 'copy', copy_of: 'a', topic_ids: ['t'] });
		expect(setBody(emptySet('Lab'), ['t'])).toMatchObject({ count: 4, topic_ids: ['t'] });
		expect(emptySet('x'.repeat(80)).name).toHaveLength(50);
	});

	it('offers a topic its own purposes first (D-192)', () => {
		const t = (id: string) => ({ id, name: id });
		const sets = [{ id: 'trip', topics: [] }, { id: 'lab2', topics: [t('plants'), t('light')] }, { id: 'lab1', topics: [t('plants')] }];
		expect(forTopic(sets, 'plants').here.map((s) => s.id)).toEqual(['lab2', 'lab1']);
		expect(forTopic(sets, 'plants').others.map((s) => s.id)).toEqual(['trip']);
		expect(forTopic(sets, null).here).toEqual([]);
		expect(suggested(sets, 'plants')).toBe('lab2');
		expect(suggested(sets, 'soil')).toBeNull();
		expect(suggested(sets)).toBeNull();
	});

	it('says where a set stands', () => {
		const when = () => 'noon';
		const set = { phase: 'joining', join_until: 'x', lead_until: null, leaders: 'vote' } as const;
		expect(phaseText(set, when)).toBe('Students are joining until noon');
		expect(phaseText({ ...set, join_until: null }, when)).toBe('Students are joining');
		expect(phaseText({ ...set, phase: 'leader', lead_until: 'x' }, when)).toBe('Groups are voting for leaders until noon');
		expect(phaseText({ ...set, phase: 'leader', leaders: 'teacher' }, when)).toBe('Choose each group’s leader');
		expect(phaseText({ ...set, phase: 'done' }, when)).toBe('Ready');
	});

	it('knows what a student still has to do', () => {
		expect(todo(mine({}))).toBe('join');
		expect(todo(mine({ group_id: 'g' }))).toBe('');
		expect(todo(mine({ phase: 'leader', group_id: 'g' }))).toBe('vote');
		expect(todo(mine({ phase: 'leader', group_id: 'g', vote: 'u' }))).toBe('');
		expect(todo(mine({ phase: 'leader', group_id: 'g', leaders: 'teacher' }))).toBe('');
		expect(todo(mine({ phase: 'done', group_id: 'g' }))).toBe('');
	});
});
