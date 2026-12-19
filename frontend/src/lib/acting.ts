// An admin opens the platform as a teacher (D-186). Both ways load the next
// page anew, so nothing kept for one person is shown to the other.
import { api, ApiError } from './api';
import { tr } from './i18n/i18n.svelte';
import { confirmDialog } from './ui/dialog.svelte';
import { toast } from './ui/toast.svelte';

export async function openAsTeacher(t: { id: string; name: string }, to = '/dashboard') {
	const ok = await confirmDialog({
		title: tr('Open the platform as {0}?', [t.name]),
		body: tr('You see and run their courses, quizzes and results as they do, for up to two hours. Every change you make is logged in your name. Their messages, account and connected accounts stay private.'),
		confirm: tr('Open as teacher')
	});
	if (!ok) return;
	try {
		await api.post(`/api/admin/users/${t.id}/act`);
		location.assign(to);
	} catch (e) {
		toast(e instanceof ApiError ? e.message : tr('Could not open it'), 'error');
	}
}

export async function stopActing() {
	try {
		await api.post('/api/auth/acting/stop');
		location.assign('/admin');
	} catch (e) {
		toast(e instanceof ApiError ? e.message : tr('Could not stop'), 'error');
	}
}
