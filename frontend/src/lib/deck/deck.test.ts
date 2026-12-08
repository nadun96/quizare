import { describe, expect, it } from 'vitest';
import { asStage, canTurn, roomPath, turnsText, type Screen } from './deck.svelte';

const sc: Screen = { deck_id: 'd', title: 'Rivers', owner: 'Amaya', slide: 2, slides: 5, presenting: false, mine: false };

describe('slides in meetings and tutoring (D-170)', () => {
	it('says who presents', () => {
		expect(turnsText({ ...sc, presenting: true })).toBe('You are presenting');
		expect(turnsText({ ...sc, presenter_name: 'Amaya' })).toBe('Amaya is presenting');
		expect(turnsText(sc)).toBe('The teacher is presenting');
	});
	it('lets the teacher or the presenter turn', () => {
		expect(canTurn(sc, true)).toBe(true);
		expect(canTurn({ ...sc, presenting: true }, false)).toBe(true);
		expect(canTurn(sc, false)).toBe(false);
	});
	it('draws the screen like a group presentation', () => {
		const st = asStage(sc);
		expect(st.submission_id).toBe('d');
		expect(st.group).toBe('Amaya');
		expect(st.rating).toBe(false);
	});
	it('addresses rooms', () => {
		expect(roomPath('meetings', 'm1')).toBe('/api/rooms/meetings/m1');
		expect(roomPath('tutoring', 't1')).toBe('/api/rooms/tutoring/t1');
	});
});
