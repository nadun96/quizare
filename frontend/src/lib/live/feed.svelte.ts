// Keeps a quiz session's progress up to date (D-198): asks again at the pace
// the server gives, and rests while the page is hidden.
import { api, ApiError } from '../api';
import type { SessionProgress } from './progress';

export class ProgressFeed {
	view = $state<SessionProgress | null>(null);
	offline = $state(false);
	problem = $state('');

	/** Starts following a session; the function it returns stops. */
	follow(id: string): () => void {
		let timer: ReturnType<typeof setTimeout>;
		let stopped = false;
		this.view = null;
		this.problem = '';
		const round = async () => {
			if (!document.hidden || !this.view) {
				try {
					const v = await api.get<SessionProgress>(`/api/teacher/sessions/${id}/progress`);
					if (stopped) return;
					this.view = v;
					this.offline = false;
					this.problem = '';
				} catch (e) {
					if (stopped) return;
					if (e instanceof ApiError && !this.view) this.problem = e.message;
					else this.offline = true; // the next one tries again
				}
			}
			if (!stopped) timer = setTimeout(round, Math.max(1000, this.view?.refresh_ms ?? 3000));
		};
		round();
		return () => {
			stopped = true;
			clearTimeout(timer);
		};
	}
}
