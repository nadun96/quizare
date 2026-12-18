// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte';
import { deflateRawSync } from 'node:zlib';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { docxParagraphs } from './docx';
import { answerLines, fileKind, fromPoll, fromSession, mixed, type PaperQuestion, type RunLike, type SessionResult } from './paper';
import PaperQuestionView from './PaperQuestion.svelte';

afterEach(() => {
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
});

const opts = [{ id: 'o1', text: 'Paris' }, { id: 'o2', text: 'Rome' }];
const mark = (id: string, over = {}) => ({ question_id: id, type: 'SINGLE' as const, text: id, body: { options: opts }, response: { selected: ['o1'] }, key: { correct: ['o2'] }, status: 'marked', score: 0, max_score: 2, feedback: 'Look again', ai_feedback: '', ...over });
const result: SessionResult = { attempt_id: 'a1', user_id: 'u1', name: 'Ann', student_number: 'S1', score: 1, max_score: 4, pct: 25, complete: false, invalidated: false, marks: [mark('q2'), mark('q1', { status: 'needs_manual', score: null })] };

describe('papers to print (D-183)', () => {
	it('prints a session in the quiz’s order, as it was when taken', () => {
		const quiz = [{ id: 'q1', type: 'SINGLE' as const, text: 'changed since', body: {}, key: {}, marks: 9, resources: null }, { id: 'q2', type: 'SINGLE' as const, text: '', body: {}, key: {}, marks: 1, resources: null }];
		const p = fromSession('T', 'c1', null, [result], quiz);
		expect(p.questions.map((q) => [q.id, q.text, q.max])).toEqual([['q1', 'q1', 2], ['q2', 'q2', 2]]);
		expect(p.people[0]).toMatchObject({ name: 'Ann', number: 'S1', pct: 25, note: 'incomplete', files: '/api/teacher/attempts/a1/files' });
		expect(p.people[0].answers.q1.pending).toBe(true);
		// Nobody took it: the quiz itself.
		expect(fromSession('T', null, null, [], quiz).questions.map((q) => q.max)).toEqual([9, 1]);
	});

	it('prints a poll in the same shape', () => {
		const run: RunLike = { title: 'P', scoring: true, people: [{ id: 'p1', name: '', score: 50, answers: { a: { selected: ['o1'] }, b: { number: 3 } }, scores: { a: 50 }, feedback: { b: 'Close' } }],
			questions: [{ id: 'a', text: 'A', type: 'SINGLE', points: 100, body: { options: opts }, key: { correct: ['o1'] } }, { id: 'b', text: 'B', type: 'NUMBER', points: 100, body: { unit: 'kg' } }] };
		const p = fromPoll(run, null, '/f');
		expect(p.marked).toBe(true);
		expect(p.questions[1]).toMatchObject({ max: null, body: { input: { unit: 'kg' } } }); // no right answer: no points
		expect(p.people[0]).toMatchObject({ score: 50, max: 100 });
		expect(p.people[0].answers.b).toMatchObject({ response: { input: { number: 3 } }, ai: 'Close', score: null });
	});

	it('never lists matches or ranked items in the order that gives the answer away', () => {
		const cs = ['a', 'b', 'c'].map((id) => ({ id, text: id }));
		for (let i = 0; i < 50; i++) {
			const m = mixed(cs, 'q' + i).map((c) => c.id);
			expect(m.join('')).not.toBe('abc');
			expect([...m].sort().join('')).toBe('abc');
			expect(mixed(cs, 'q' + i).map((c) => c.id)).toEqual(m);
		}
		expect(mixed(undefined, 'x')).toEqual([]);
	});

	it('knows how a file goes on paper, and how much room an answer needs', () => {
		const k = (name: string, content_type: string) => fileKind({ name, content_type });
		expect([k('a.png', 'image/png'), k('a.pdf', 'application/pdf'), k('a.docx', 'application/octet-stream'), k('a.txt', 'text/plain; charset=utf-8'), k('a.webm', 'video/webm'), k('a.xlsx', 'application/zip')])
			.toEqual(['image', 'pdf', 'word', 'text', 'media', 'other']);
		const q = (type: PaperQuestion['type'], body = {}) => answerLines({ type, body } as PaperQuestion);
		expect([q('ESSAY'), q('ESSAY', { word_limit: 9000 }), q('SHORT_TEXT')]).toEqual([10, 24, 1]);
	});

	function text(props: Record<string, unknown>) {
		const target = document.createElement('div');
		document.body.append(target);
		const q: PaperQuestion = { id: 'q1', type: 'SINGLE', text: 'Capital of Italy?', format: '', body: { options: opts }, key: { correct: ['o2'] }, max: 2, resources: [] };
		const c = mount(PaperQuestionView, { target, props: { q, n: 1, mode: 'answered', answer: { response: { selected: ['o1'] }, score: 0, feedback: 'Look again', ai: '' }, showKey: true, showMarks: true, showFeedback: true, showFiles: true, ...props } as never });
		flushSync();
		const out = target.textContent ?? '';
		unmount(c);
		return out.replace(/\s+/g, ' ');
	}
	it('shows the answer, the right one, marks and feedback, or leaves them out', () => {
		const full = text({});
		expect(full).toContain('Paris (chosen)');
		expect(full).toMatch(/Rome ✓/);
		expect(full).toContain('0 / 2');
		expect(full).toContain('Look again');
		const bare = text({ showKey: false, showMarks: false, showFeedback: false });
		for (const x of ['✓', '/ 2', 'Look again']) expect(bare).not.toContain(x);
		const blank = text({ mode: 'blank', answer: undefined, showKey: false });
		expect(blank).not.toContain('chosen');
		expect(blank).not.toContain('✓');
		expect(blank).toContain('(2)');
	});

	it('keeps a statement table a table (Tailwind has a .grid of its own)', () => {
		const target = document.createElement('div');
		const q = { id: 'q1', type: 'LIKERT', text: 'This lesson', format: '', body: { input: { rows: [{ id: 'r', text: 'was clear' }], scale: ['No', 'Yes'] } }, key: null, max: null, resources: [] };
		const c = mount(PaperQuestionView, { target, props: { q, n: 1, mode: 'blank', showKey: false, showMarks: false, showFeedback: false, showFiles: false } as never });
		flushSync();
		const table = target.querySelector('table')!;
		expect([...table.classList]).not.toContain('grid');
		expect(table.querySelectorAll('tbody td').length).toBe(2);
		unmount(c);
	});

	it('reads the words of a Word document', async () => {
		const xml = '<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Plants </w:t></w:r><w:r><w:t xml:space="preserve">use light</w:t><w:br/><w:t>daily</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p><w:pPr><w:numPr/></w:pPr><w:r><w:t>ශාක</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>';
		expect(await docxParagraphs(zip([['[Content_Types].xml', '<x/>'], ['word/document.xml', xml]]))).toEqual(['Plants use light\ndaily', '• ශාක']);
		await expect(docxParagraphs(zip([['other.xml', '<x/>']]))).rejects.toThrow('not a Word document');
		await expect(docxParagraphs(new TextEncoder().encode('just text, nothing packed').buffer as ArrayBuffer)).rejects.toThrow();
		// A tiny file that unpacks to a huge one is refused.
		await expect(docxParagraphs(zip([['word/document.xml', 'a'.repeat(9 * 1024 * 1024)]]))).rejects.toThrow('too large');
	});
});

/** A minimal zip archive. */
function zip(files: [string, string][]): ArrayBuffer {
	const parts: Buffer[] = [], dir: Buffer[] = [];
	let at = 0;
	for (const [name, text] of files) {
		const n = Buffer.from(name), data = deflateRawSync(Buffer.from(text));
		const local = Buffer.alloc(30);
		local.writeUInt32LE(0x04034b50, 0);
		local.writeUInt16LE(8, 8);
		local.writeUInt32LE(data.length, 18);
		local.writeUInt16LE(n.length, 26);
		const c = Buffer.alloc(46);
		c.writeUInt32LE(0x02014b50, 0);
		c.writeUInt16LE(8, 10);
		c.writeUInt32LE(data.length, 20);
		c.writeUInt16LE(n.length, 28);
		c.writeUInt32LE(at, 42);
		parts.push(local, n, data);
		dir.push(c, n);
		at += 30 + n.length + data.length;
	}
	const d = Buffer.concat(dir), end = Buffer.alloc(22);
	end.writeUInt32LE(0x06054b50, 0);
	end.writeUInt16LE(files.length, 10);
	end.writeUInt32LE(d.length, 12);
	end.writeUInt32LE(at, 16);
	return new Uint8Array(Buffer.concat([...parts, d, end])).buffer;
}
