// Slides in meetings and tutoring sessions (D-170): the room's teacher shows
// one of their presentations or an upload; students upload theirs when
// allowed and present when handed the controls; everyone follows the screen.
import { api } from '../api';
import { countPages, deckToPdfVia, fileKind, renderPdfSlides } from '../presentation/presentation';

export type RoomKind = 'meetings' | 'tutoring';

export type Deck = { id: string; title: string; file_name: string; slides: number; ready: boolean; owner_id: string; owner: string; mine: boolean; created_at: string };

export type Screen = { deck_id: string; title: string; owner: string; slide: number; slides: number; presenter_name?: string; presenting: boolean; mine: boolean };

export type RoomView = { can_control: boolean; student_decks: boolean; can_upload: boolean; can_convert: boolean; screen: Screen | null; decks: Deck[] };

export type RoomPresentation = { id: string; title: string; topic: string; slides: number };

export const MAX_SLIDES = 100;

export const roomPath = (kind: RoomKind, id: string) => `/api/rooms/${kind}/${id}`;
export const slideUrl = (deckId: string, n: number) => `/api/decks/${deckId}/slides/${n}`;

/** Whoever turns the slides, in words. */
export function turnsText(sc: Pick<Screen, 'presenting' | 'presenter_name'>): string {
	if (sc.presenting) return 'You are presenting';
	if (sc.presenter_name) return `${sc.presenter_name} is presenting`;
	return 'The teacher is presenting';
}

/** Whether this person may turn the slides now. */
export const canTurn = (sc: Pick<Screen, 'presenting'>, control: boolean) => control || sc.presenting;

/** The screen as StageCard draws it. */
export function asStage(sc: Screen) {
	return { submission_id: sc.deck_id, task_id: '', task: '', title: sc.title, group: sc.owner, slide: sc.slide, slides: sc.slides, presenter_name: sc.presenter_name, presenting: sc.presenting, mine: sc.mine, rating: false, my_stars: 0, started_at: '' };
}

/** Follows a room's screen, asking every second and a half while the page shows. */
export class ScreenWatch {
	screen = $state<Screen | null>(null);
	gone = $state(false); // the room has no slides (a tutoring room not opened yet)
	private timer: ReturnType<typeof setInterval> | undefined;
	constructor(private path: () => string) {}

	async refresh() {
		try {
			const r = await api.get<{ screen: Screen | null }>(this.path() + '/screen');
			this.screen = r.screen;
			this.gone = false;
		} catch {
			this.gone = true;
		}
	}
	start() {
		this.stop();
		this.refresh();
		this.timer = setInterval(() => {
			if (typeof document === 'undefined' || !document.hidden) this.refresh();
		}, 1500);
	}
	stop() {
		clearInterval(this.timer);
		this.timer = undefined;
	}
}

/** Uploads a file into the room as a deck: PowerPoint through the teacher's Drive, then each page as a slide. */
export async function uploadDeck(kind: RoomKind, roomId: string, file: File, title: string, progress: (done: number, total: number, stage: string) => void): Promise<Deck> {
	let pdf = file;
	const k = fileKind(file.name);
	if (!k) throw new Error('Choose a PDF or a PowerPoint file');
	if (k === 'deck') {
		progress(0, 0, 'Turning PowerPoint into slides…');
		pdf = await deckToPdfVia(roomPath(kind, roomId) + '/decks/convert', file);
	}
	const total = await countPages(pdf);
	if (total > MAX_SLIDES) throw new Error(`This has ${total} pages; at most ${MAX_SLIDES}, please`);
	const d = await api.post<Deck>(roomPath(kind, roomId) + '/decks', { title, file_name: file.name, slides: total });
	progress(0, total, 'Uploading slides…');
	await renderPdfSlides(pdf, MAX_SLIDES, async (n, all, slide) => {
		const form = new FormData();
		form.append('image', slide.image, `slide-${n}.jpg`);
		form.append('text', slide.text);
		await api.put<void>(`/api/decks/${d.id}/slides/${n}`, form);
		progress(n, all, 'Uploading slides…');
	});
	return api.post<Deck>(`/api/decks/${d.id}/finish`);
}
