import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A one-column grid without columns grows to its widest line that doesn't
// wrap, and on a phone takes the whole page with it (2.65.1). Grids that
// centre one thing, or set their rows, size themselves on purpose.
function files(dir: string): string[] {
	return readdirSync(dir, { withFileTypes: true }).flatMap((f) => (f.isDirectory() ? files(join(dir, f.name)) : /\.(svelte|css)$/.test(f.name) ? [join(dir, f.name)] : []));
}

describe('phone layout', () => {
	it('gives every stacked grid a column that can shrink', () => {
		const bad: string[] = [];
		for (const f of files('src')) {
			if (/paper/i.test(f)) continue; // printed sheets have a fixed width
			const src = readFileSync(f, 'utf8');
			for (const line of src.split('\n')) {
				if (!/\{.*display: grid;/.test(line) || /grid-template|place-items|justify-items: (center|stretch)|inline-grid|grid-auto|\.tip|\.tab-more/.test(line)) continue;
				const name = line.split('{')[0].trim();
				if (!src.split('\n').some((l) => l !== line && l.includes(name + ' {') && l.includes('grid-template-columns'))) bad.push(f + ': ' + name);
			}
		}
		expect(bad).toEqual([]);
	});

	it('keeps tab bars on one line, over daisyUI', () => {
		const css = readFileSync('src/app.css', 'utf8');
		const layer = css.slice(0, css.indexOf('.tabs-scroll')).match(/@layer (\w+) \{/g)?.at(-1);
		expect(layer).toBe('@layer utilities {');
	});
});
