// The words of a Word document (.docx), to print an uploaded answer (D-183):
// headings, paragraphs, lists and table cells, without its pictures or layout.
// Reading it here keeps a student's file from ever being opened on the server.

const MAX_XML = 8 * 1024 * 1024; // unpacked: a small file can unpack to a huge one

async function inflate(data: Uint8Array<ArrayBuffer>): Promise<Uint8Array> {
	const packed = new ReadableStream<Uint8Array<ArrayBuffer>>({ start: (c) => (c.enqueue(data), c.close()) });
	const reader = packed.pipeThrough(new DecompressionStream('deflate-raw')).getReader();
	const parts: Uint8Array[] = [];
	let size = 0;
	for (;;) {
		const { done, value } = await reader.read();
		if (done) break;
		size += value.length;
		if (size > MAX_XML) {
			await reader.cancel();
			throw new Error('too large');
		}
		parts.push(value);
	}
	const out = new Uint8Array(size);
	let at = 0;
	for (const p of parts) {
		out.set(p, at);
		at += p.length;
	}
	return out;
}

/** One file of a zip archive, or null when it isn't there. */
export async function unzip(buf: ArrayBuffer, name: string): Promise<Uint8Array | null> {
	const v = new DataView(buf);
	// The directory's end is in the last 64 KB, after it only a comment.
	let end = buf.byteLength - 22;
	const stop = Math.max(0, end - 65535);
	while (end >= stop && v.getUint32(end, true) !== 0x06054b50) end--;
	if (end < stop) throw new Error('not a zip file');
	let at = v.getUint32(end + 16, true);
	for (let i = v.getUint16(end + 10, true); i > 0; i--) {
		if (v.getUint32(at, true) !== 0x02014b50) throw new Error('damaged');
		const method = v.getUint16(at + 10, true), size = v.getUint32(at + 20, true);
		const n = v.getUint16(at + 28, true), extra = v.getUint16(at + 30, true), comment = v.getUint16(at + 32, true);
		if (new TextDecoder().decode(new Uint8Array(buf, at + 46, n)) === name) {
			const local = v.getUint32(at + 42, true);
			const start = local + 30 + v.getUint16(local + 26, true) + v.getUint16(local + 28, true);
			const data = new Uint8Array(buf, start, size);
			if (method === 0) return data;
			if (method !== 8) throw new Error('unknown compression');
			return inflate(data);
		}
		at += 46 + n + extra + comment;
	}
	return null;
}

const W = 'http://schemas.openxmlformats.org/wordprocessingml/2006/main';

/** The document's paragraphs, in order. */
export async function docxParagraphs(buf: ArrayBuffer): Promise<string[]> {
	const xml = await unzip(buf, 'word/document.xml');
	if (!xml) throw new Error('not a Word document');
	const doc = new DOMParser().parseFromString(new TextDecoder().decode(xml), 'application/xml');
	if (doc.getElementsByTagName('parsererror').length) throw new Error('damaged');
	const out: string[] = [];
	for (const p of doc.getElementsByTagNameNS(W, 'p')) {
		let s = '';
		for (const n of p.getElementsByTagNameNS(W, '*')) {
			// A paragraph inside this one (a text box) comes on its own.
			if (paragraphOf(n) !== p) continue;
			if (n.localName === 't') s += n.textContent ?? '';
			else if (n.localName === 'tab') s += n.parentElement?.localName === 'r' ? '\t' : '';
			else if (n.localName === 'br' || n.localName === 'cr') s += '\n';
			else if (n.localName === 'numPr') s = '• ' + s;
		}
		out.push(s);
	}
	return out;
}

function paragraphOf(n: Element): Element | null {
	for (let e = n.parentElement; e; e = e.parentElement) if (e.localName === 'p' && e.namespaceURI === W) return e;
	return null;
}
