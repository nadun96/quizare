<script lang="ts">
	import '@fontsource-variable/fredoka';
	import '$lib/poll/toon.css';
	import { lookAttrs } from '$lib/look.svelte';
	import { roomPath, ScreenWatch } from '$lib/deck/deck.svelte';
	import RoomScreen from '$lib/deck/RoomScreen.svelte';
	import RoomSlides from '$lib/deck/RoomSlides.svelte';
	import { localeTag, tr } from '$lib/i18n/i18n.svelte';
	// A tutoring session's room (D-59): the waiting room, the broadcast, the
	// teacher's controls, raised hands, chat, breakout groups (D-79) and
	// recording the presenter (D-80).
	// Joining needs a login (TS-FR-02); phones and tablets join too (D-117).
	import { onDestroy, onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError } from '$lib/api';
	import { auth, loginUrl } from '$lib/session.svelte';
	import QrCode from '$lib/QrCode.svelte';
	import { confirmDialog } from '$lib/ui/dialog.svelte';
	import { toast } from '$lib/ui/toast.svelte';
	import { canShareScreen, TutorClient, TutorSocket, tutoringConfig, type SocketEvent } from '$lib/tutoring/client';
	import { rejoinDelay, SessionMedia, type Tile, type Tokens } from '$lib/tutoring/media.svelte';
	import TrackView from '$lib/tutoring/TrackView.svelte';
	import ChatPanel from '$lib/tutoring/ChatPanel.svelte';
	import PeoplePanel from '$lib/tutoring/PeoplePanel.svelte';
	import ReactionsBar from '$lib/tutoring/ReactionsBar.svelte';
	import DeviceCheck from '$lib/tutoring/DeviceCheck.svelte';
	import StageGrid from '$lib/tutoring/StageGrid.svelte';
	import type { ReactionCounts } from '$lib/tutoring/reactions';
	import GroupsPanel from '$lib/tutoring/GroupsPanel.svelte';
	import RecordingsList from '$lib/tutoring/RecordingsList.svelte';
	import ResourcesPanel from '$lib/tutoring/ResourcesPanel.svelte';
	import SessionTiming from '$lib/tutoring/SessionTiming.svelte';
	import BoardControls from '$lib/tutoring/BoardControls.svelte';
	import { fit, loadDock, saveDock, type Dock } from '$lib/tutoring/dock';
	import Icon, { type IconName } from '$lib/ui/Icon.svelte';
	import IconBtn from '$lib/ui/IconBtn.svelte';
	import SessionPolls from '$lib/tutoring/SessionPolls.svelte';
	import PollTake from '$lib/poll/PollTake.svelte';
	import Whiteboard from '$lib/board/Whiteboard.svelte';
	import { BoardState, type BoardEvent, type BoardView, type NewStroke, type Stroke } from '$lib/board/strokes.svelte';
	import { PresenterRecorder } from '$lib/tutoring/recorder.svelte';
	import { sentence, withBudget } from '$lib/tutoring/budget';
	import { broadcasterName, CHAT_MODES, groupNow, isBroadcaster, isStaffRole, LAYOUTS, publishTarget, secondsLeft, STEP_LABELS, type Attendee, type AutoOffStep, type ChatMessage, type Recording, type Resources, type TutoringSession, type TutoringView } from '$lib/tutoring/types';

	const code = page.params.code ?? '';
	const client = new TutorClient();
	let view = $state<TutoringView | null>(null);
	let messages = $state<ChatMessage[]>([]);
	let problem = $state(''); // why we can't show the room
	let closed = $state(''); // why the service closed our connection
	let socketStatus = $state<'open' | 'reconnecting' | 'closed'>('reconnecting');
	let audioHost = $state<HTMLDivElement>();
	const media = new SessionMedia(() => audioHost, (m) => toast(m, 'error'));
	media.forceRelay = page.url.searchParams.get('relay') === '1'; // checking the relay (D-83)
	let socket: TutorSocket | null = null;
	type Side = 'chat' | 'people' | 'groups' | 'recordings' | 'attendance' | 'resources' | 'board' | 'poll' | 'slides' | 'settings';
	let side = $state<Side>('chat');
	// The side panel (D-116): opened from the toolbar under the video, docked
	// beside it or floating over it, as the person chose last on this device.
	let panelOpen = $state(typeof window === 'undefined' || window.innerWidth > 640); // a phone starts with the video
	let dock = $state<Dock>(loadDock());
	let vw = $state(1280);
	let vh = $state(800);
	const placed = $derived(fit(dock, vw, vh));
	function show(s: Side) {
		if (panelOpen && side === s) {
			panelOpen = false;
			return;
		}
		panelOpen = true;
		side = s;
		if (s === 'recordings') loadRecordings();
		else if (s === 'attendance') showAttendance();
		else if (s === 'resources') showResources();
	}
	function setDock(d: Partial<Dock>) {
		dock = fit({ ...dock, ...d }, vw, vh);
		saveDock(dock);
	}
	// Dragging: the docked panel's edge sets its width; a floating panel moves by its title bar.
	function drag(e: PointerEvent, what: 'width' | 'move' | 'height') {
		if (e.button !== 0 || vw <= 640) return;
		e.preventDefault();
		const start = { x: e.clientX, y: e.clientY, d: placed };
		const el = e.currentTarget as HTMLElement;
		el.setPointerCapture(e.pointerId);
		const move = (m: PointerEvent) => {
			const dx = m.clientX - start.x;
			const dy = m.clientY - start.y;
			dock = fit(what === 'width' ? { ...start.d, width: start.d.width - dx } : what === 'height' ? { ...start.d, h: start.d.h + dy } : { ...start.d, x: Math.max(0, start.d.x + dx), y: Math.max(0, start.d.y + dy) }, vw, vh);
		};
		const up = () => {
			el.removeEventListener('pointermove', move);
			el.removeEventListener('pointerup', up);
			el.removeEventListener('pointercancel', up);
			saveDock(dock);
		};
		el.addEventListener('pointermove', move);
		el.addEventListener('pointerup', up);
		el.addEventListener('pointercancel', up);
	}
	// Arrow keys do what dragging does, for the keyboard.
	function nudge(e: KeyboardEvent, what: 'width' | 'move' | 'height') {
		const step = e.shiftKey ? 64 : 16;
		const k: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
		const v = k[e.key];
		if (!v) return;
		e.preventDefault();
		const d = placed;
		setDock(what === 'width' ? { width: d.width - v[0] } : what === 'height' ? { h: d.h + v[1] } : { x: Math.max(0, d.x + v[0]), y: Math.max(0, d.y + v[1]) });
	}
	// What the session sends now, pushed to the teachers every 2 s (D-81).
	let resources = $state<Resources | null>(null);
	async function showResources() {
		if (view && !resources) resources = await client.get<Resources>(`/api/sessions/${view.session.id}/resources`).catch(() => null);
	}
	let ask = $state<{ mic: boolean; camera: boolean; screen: boolean } | null>(null);
	let offer = $state(false); // asked to broadcast (TS-FR-17)
	let myLayout = $state<TutoringSession['layout'] | null>(null); // a student's own choice (TS-FR-13)
	let lastLayout = '';
	let cameras = $state<MediaDeviceInfo[]>([]);
	let attendance = $state<Attendee[]>([]);
	let historyLoaded = false;

	// Staff: the lead teacher and co-teachers; some controls are the lead's only.
	const teacher = $derived(isStaffRole(view?.me.role));
	const lead = $derived(view?.me.role === 'teacher');
	const admitted = $derived(view?.me.state === 'admitted');
	const live = $derived(view?.session.status === 'live');
	const link = $derived(typeof location !== 'undefined' ? location.origin + '/tutor/' + code : '');
	// The broadcast, and backstage (students' and co-teachers' tracks, seen by the teachers only).
	const broadcast = $derived(media.tiles.filter((t) => !t.backstage && !t.group));
	// Breakout groups (D-79): the group this person is in (or visiting), and its people.
	const group = $derived(view ? groupNow(view) : undefined);
	const groupTiles = $derived(media.tiles.filter((t) => t.group));
	let now = $state(Date.now());
	const closingIn = $derived(secondsLeft(view?.session.groups_close_at, now));
	// Recording (D-80): the recorder runs in the browser of the teacher who started it.
	let recorder = $state<PresenterRecorder | null>(null);
	let recordings = $state<Recording[]>([]);
	const recordingHere = $derived(!!recorder && recorder.state !== 'idle' && recorder.id === view?.recording?.id);
	function startRecording() {
		if (!view) return;
		const v = view;
		recorder = new PresenterRecorder(client, v.session.id, () => {
			const who = view?.session.broadcaster_id ?? view?.session.teacher_id ?? v.session.teacher_id;
			return { ...media.presenterTracks(who), name: view ? broadcasterName(view) : 'The presenter' };
		}, (m) => toast(m, 'error'));
		recorder.start();
	}
	async function loadRecordings() {
		if (view) recordings = (await client.get<{ recordings: Recording[] }>(`/api/sessions/${view.session.id}/recordings`)).recordings;
	}
	$effect(() => {
		if (!recordingHere) return;
		const warn = (e: BeforeUnloadEvent) => e.preventDefault(); // leaving stops the recording
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	});
	const helpAsked = $derived(!!view && !!view.groups.find((g) => g.id === view!.me.group)?.help_at);
	const stageTiles = $derived(media.tiles.filter((t) => t.backstage && (teacher || t.local)));
	const main = $derived<Tile | undefined>(broadcast.find((t) => !t.local) ?? broadcast[0]);
	const others = $derived(broadcast.filter((t) => t !== main));
	const layout = $derived(myLayout ?? view?.session.layout ?? 'spotlight');
	// The whiteboard (D-85): the platform's board, drawn through the tutoring
	// API; the socket brings everyone's marks. Shown in the main room while open.
	const board = new BoardState();
	const boardShown = $derived(!!view?.session.board_open && !group);
	let boardFor = '';
	async function loadBoard() {
		if (!view) return;
		board.fetching();
		board.load(await client.get<BoardView>(`/api/sessions/${view.session.id}/board`));
	}
	$effect(() => {
		if (!view || view.me.state !== 'admitted') return;
		const key = `${view.session.id}|${view.session.board_open}|${view.session.board_mode}`;
		if (key === boardFor) return;
		boardFor = key;
		loadBoard().catch(() => {});
	});
	const boardClient = {
		add: async (strokes: NewStroke[]) => (await client.post<{ strokes: Stroke[] }>(`/api/sessions/${sid()}/board/strokes`, { strokes })).strokes,
		erase: async (ids: number[], gesture = '') => (await client.post<{ removed: number[] }>(`/api/sessions/${sid()}/board/erase`, { ids, gesture })).removed,
		clear: async () => {
			await client.post(`/api/sessions/${sid()}/board/clear`);
		}
	};
	// The lead teacher keeps only the microphone while someone else broadcasts.
	const sidelined = $derived(!!view && lead && !!view.session.broadcaster_id);
	$effect(() => {
		// A new layout from the teacher replaces a student's own choice.
		const l = view?.session.layout ?? '';
		if (l !== lastLayout) {
			lastLayout = l;
			myLayout = null;
		}
	});

	onMount(() => {
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});
	// Phone browsers can't share a screen; the button only shows where it works.
	const screenOK = typeof navigator !== 'undefined' && canShareScreen(navigator);

	$effect(() => {
		if (!auth.loaded || problem || view) return;
		if (!auth.user) {
			goto(loginUrl('/tutor/' + code), { replaceState: true });
			return;
		}
		join();
	});

	// Asked once signed in: the platform answers only signed-in people, so a
	// student opening the link in a fresh browser goes to the login first.
	async function join() {
		if (!(await tutoringConfig()).enabled) {
			problem = tr("Tutoring is unavailable on this platform.");
			return;
		}
		try {
			view = await client.post<TutoringView>('/api/join/' + encodeURIComponent(code));
			socket = new TutorSocket(client, view.session.id, onEvent, (s, reason) => {
				socketStatus = s;
				if (s === 'closed' && reason) closed ||= reason;
			});
			await socket.open();
		} catch (e) {
			problem = e instanceof ApiError ? e.message : tr("Could not open the session");
		}
	}

	// The device check (TS-FR-05): before joining, or any time.
	let checking = $state(false);

	// Quick reactions of the last minute, for the teachers (TS-FR-26).
	let reactions = $state<ReactionCounts | null>(null);

	function onEvent(e: SocketEvent) {
		switch (e.type) {
			case 'state': {
				const first = !view;
				view = e.data as TutoringView;
				if (first && view.me.role !== 'student') client.call<ReactionCounts>('GET', `/api/sessions/${view.session.id}/reactions`).then((r) => (reactions = r)).catch(() => {});
				break;
			}
			case 'reactions':
				reactions = e.data as ReactionCounts;
				break;
			case 'chat':
				if (!messages.some((m) => m.id === e.data.id)) messages = [...messages, e.data];
				break;
			case 'chat_deleted':
				messages = messages.filter((m) => m.id !== e.data.id);
				break;
			case 'ask':
				ask = e.data;
				break;
			case 'broadcast_offer':
				offer = true;
				break;
			case 'broadcast_ended':
				toast(tr("The teacher took the broadcast back"));
				break;
			case 'broadcast_answer':
				toast(e.data.accepted ? tr("{0} is broadcasting", [e.data.name]) : tr("{0} declined to broadcast", [e.data.name]), e.data.accepted ? 'info' : 'error');
				break;
			case 'ask_answer':
				toast(e.data.accepted ? tr("{0} is turning it on", [e.data.name]) : tr("{0} declined", [e.data.name]), e.data.accepted ? 'info' : 'error');
				break;
			case 'groups_opened':
				if (!teacher) toast(tr("Groups are open: you’re with your group now"));
				break;
			case 'groups_closed':
				toast(tr("The groups have closed: everyone is back together"));
				break;
			case 'announcement':
				if (!teacher) toast(`${e.data.name}: ${e.data.text}`, 'info');
				break;
			case 'group_help':
				toast(tr("{0} asks for help in their group", [e.data.name]), 'error');
				break;
			case 'poll_shown':
				if (!teacher) {
					side = 'poll'; // students answer beside the broadcast (D-86)
					panelOpen = true;
					toast(tr("A poll has started: {0}", [e.data.title]));
				}
				break;
			case 'board':
				if (board.apply(e.data as BoardEvent)) loadBoard().catch(() => {});
				break;
			// The bandwidth budget (D-81).
			case 'resources':
				resources = e.data;
				break;
			case 'auto_disabled':
				toast(e.data.message, 'error');
				if (view && isBroadcaster(view)) media.cutBack(e.data.step);
				break;
			case 'resources_available':
				toast(tr("There’s bandwidth again: turn back on {0} under Resources", [(e.data.auto_off as AutoOffStep[]).map((s) => STEP_LABELS[s].toLowerCase()).join(', ')]));
				break;
			case 'restored':
				if (e.data.step === 'fps') media.restoreFps();
				else toast(e.data.step === 'camera' ? tr("You can turn your camera back on") : tr("You can add more screens and cameras again"));
				break;
			case 'closed':
				closed = e.data?.reason ?? 'closed';
				media.disconnect();
				break;
		}
	}

	// Chat history once admitted (TS-FR-44); media once allowed in (teachers can get ready before the start).
	$effect(() => {
		if (!view || !admitted || historyLoaded) return;
		historyLoaded = true;
		client.get<{ messages: ChatMessage[] }>(`/api/sessions/${view.session.id}/chat`).then((r) => {
			const ids = new Set(r.messages.map((m) => m.id));
			messages = [...r.messages, ...messages.filter((m) => !ids.has(m.id))];
		});
	});
	$effect(() => {
		if (!view || !admitted || closed || media.state !== 'idle') return;
		if (!teacher && !live) return;
		connectMedia();
	});

	async function connectMedia() {
		if (!view) return;
		// At once, before the token arrives: a state update in the meantime
		// would otherwise join a second time, and LiveKit closes the first
		// connection for the same person (DUPLICATE_IDENTITY).
		media.state = 'connecting';
		try {
			const t = await client.post<Tokens>(`/api/sessions/${view.session.id}/media-token`);
			await media.connect(t, publishTarget(view));
			routed = routeKey(view);
		} catch (e) {
			media.state = 'error';
			media.error = e instanceof ApiError ? e.message : 'Could not join the video';
		}
	}

	// The video coming back after a drop counts as a reconnect, for the admin's monitoring (D-82).
	let videoWasDown = false;
	$effect(() => {
		const st = media.state;
		if (st === 'reconnecting' || st === 'disconnected' || st === 'error') videoWasDown = true;
		else if (st === 'connected' && videoWasDown && view) {
			videoWasDown = false;
			client.post(`/api/sessions/${view.session.id}/media-reconnected`).catch(() => {});
		}
	});

	// The video connection never came up, or LiveKit gave up reconnecting:
	// join again, waiting longer each time (2 s doubling to 30 s).
	let rejoins = 0;
	$effect(() => {
		if (media.state === 'connected') rejoins = 0;
		if (closed || (media.state !== 'error' && media.state !== 'disconnected')) return;
		const t = setTimeout(() => {
			if (!closed) media.state = 'idle';
		}, rejoinDelay(rejoins++));
		return () => clearTimeout(t);
	});

	// When the broadcaster changes, or a student is first allowed to share,
	// media moves: new tokens, publishing to the other room (D-60).
	let routed = '';
	const routeKey = (v: TutoringView) => `${publishTarget(v)}|${v.me.allow_mic || v.me.allow_camera || v.me.allow_screen}|${groupNow(v)?.id ?? ''}`;
	$effect(() => {
		if (!view || media.state !== 'connected') return;
		const key = routeKey(view);
		if (!routed || key === routed) return;
		routed = key;
		const v = view;
		client.post<Tokens>(`/api/sessions/${v.session.id}/media-token`).then((t) => media.update(t, publishTarget(v)), () => {});
	});

	onDestroy(() => {
		recorder?.stop();
		socket?.close();
		media.disconnect();
	});

	const sid = () => view!.session.id;
	async function act(f: () => Promise<unknown>, ok?: string) {
		try {
			await f();
			if (ok) toast(ok);
		} catch (e) {
			toast(e instanceof ApiError ? e.message : tr("That didn’t work"), 'error');
		}
	}
	// Starting checks the session's plan against the server's budget (TS-FR-32).
	async function start() {
		try {
			if (await withBudget((force) => client.post(`/api/sessions/${sid()}/start`, { force }), 'Start anyway')) toast(tr("The session is live"));
		} catch (e) {
			toast(e instanceof ApiError ? sentence(e.message) : tr("That didn’t work"), 'error');
		}
	}
	async function end() {
		if (!(await confirmDialog({ title: tr("End the session for everyone?"), body: tr("Everyone is disconnected and all video stops. Nobody can join again."), confirm: tr("End session"), danger: true }))) return;
		act(() => client.post(`/api/sessions/${sid()}/end`));
	}
	const settings = (s: Record<string, unknown>) => act(() => client.put(`/api/sessions/${sid()}/settings`, s));
	// Its look (D-169): classic, or the cartoon look of polls.
	const la = $derived(lookAttrs(view?.session.look ?? 'classic'));
	const hand = (raised: boolean) => act(() => client.put(`/api/sessions/${sid()}/hand`, { raised }));
	const help = (on: boolean) => act(() => client.put(`/api/sessions/${sid()}/help`, { on }), on ? 'Your teachers have been asked to come to your group' : undefined);
	const choose = (groupId: number) => act(() => client.put(`/api/sessions/${sid()}/my-group`, { group_id: groupId }));

	// Devices: only ever after the person's own click (PO-3). A student just
	// allowed may not have joined backstage yet; join it first.
	async function deviceAct(f: () => Promise<unknown>) {
		try {
			if (view && !media.joined(publishTarget(view))) {
				const t = await client.post<Tokens>(`/api/sessions/${view.session.id}/media-token`);
				await media.update(t, publishTarget(view));
				routed = routeKey(view);
			}
			await f();
		} catch (e) {
			const msg = e instanceof Error ? e.message : String(e);
			toast(/Permission|NotAllowed/i.test(msg) ? tr("Your browser blocked it. Allow the camera, microphone or screen for this site in the browser’s settings.") : msg, 'error');
		}
	}
	// The broadcaster asks before sending one more screen or camera to everyone (TS-FR-32).
	async function addTrack(kind: 'screen' | 'camera', f: () => Promise<unknown>) {
		if (view && live && isBroadcaster(view) && publishTarget(view) === 'main') {
			try {
				if (!(await withBudget((force) => client.post(`/api/sessions/${sid()}/budget/track`, { kind, force }), 'Send it anyway'))) return;
			} catch (e) {
				toast(e instanceof ApiError ? sentence(e.message) : tr("That didn’t work"), 'error');
				return;
			}
		}
		await deviceAct(f);
	}
	async function loadCameras() {
		cameras = await media.cameras();
	}
	// Picking from a menu closes it.
	const closeMenu = (e: Event) => ((e.currentTarget as HTMLElement).closest('details')?.removeAttribute('open'));
	async function acceptAsk() {
		const a = ask;
		ask = null;
		answer(true);
		if (a?.mic) await deviceAct(() => media.setMic(true));
		if (a?.camera) await deviceAct(() => media.addCamera());
		if (a?.screen) await deviceAct(() => media.addScreen());
	}
	// The teachers see whether a request was accepted or declined (TS-FR-22).
	const answer = (accepted: boolean) => client.post(`/api/sessions/${sid()}/ask-answer`, { accepted }).catch(() => {});
	function declineAsk() {
		ask = null;
		answer(false);
	}
	async function answerOffer(accept: boolean) {
		offer = false;
		await act(() => client.post(`/api/sessions/${sid()}/broadcast-answer`, { accept }), accept ? 'You are broadcasting: share your screen or camera' : undefined);
	}
	async function showAttendance() {
		attendance = (await client.get<{ attendance: Attendee[] }>(`/api/sessions/${sid()}/attendance`)).attendance;
	}
	const minutes = (s: number) => Math.round(s / 60);
	const panelTitle = $derived<Record<Side, string>>({ chat: 'Chat', people: 'People', groups: 'Groups', recordings: 'Recordings', attendance: 'Attendance', resources: 'Resources', board: 'Whiteboard', poll: teacher ? 'Polls' : 'Poll', slides: 'Slides', settings: 'Session settings' });
	// Slides on the session's screen (D-170), followed while here.
	const roomScreen = new ScreenWatch(() => roomPath('tutoring', view?.session.id ?? ''));
	const sessionId = $derived(view?.session.id ?? '');
	$effect(() => {
		if (sessionId) roomScreen.start();
		return () => roomScreen.stop();
	});
	async function leave() {
		if (recordingHere && !(await confirmDialog({ title: tr("Leave and stop recording?"), body: tr("The recording runs in this browser, so leaving stops and saves it."), confirm: tr("Leave") }))) return;
		goto(auth.home());
	}
	const closedText: Record<string, string> = {
		ended: 'The session has ended.',
		removed: 'The teacher removed you from this session.',
		refused: 'The teacher didn’t admit you to this session.',
		replaced: 'You opened this session in another tab or window, so this one has closed.',
		expired: 'Your sign-in expired. Reload the page to continue.'
	};
</script>

<svelte:head><title>{tr("{0} · Classroom Quiz", [view?.session.title ?? tr("Tutoring")])}</title></svelte:head>

<svelte:window bind:innerWidth={vw} bind:innerHeight={vh} />

{#snippet tool(icon: IconName, label: string, onclick: () => void, o: { on?: boolean; pressed?: boolean; disabled?: boolean; tip?: string; badge?: string; warn?: boolean } = {})}
	<button type="button" class="btn btn-ghost tool" class:on={o.on} class:warn={o.warn} aria-pressed={o.pressed} disabled={o.disabled} title={o.tip ?? label} {onclick}>
		<span class="ico"><Icon name={icon} size={20} />{#if o.badge}<span class="tbadge">{o.badge}</span>{/if}</span>
		<span class="lbl">{label}</span>
	</button>
{/snippet}

<div class="look-root toon" class:classic={!la.cartoon} data-theme={la.theme} style={la.style}>
{#if problem || closed || !view}
	<div class="center-screen">
		{#if problem}
			<div class="card card-border bg-base-100 p-6 vstack"><h1 class="m-0 text-xl">{tr("Tutoring")}</h1><p class="m-0">{problem}</p><div><a class="btn btn-sm" href={auth.home()}>{tr("Home")}</a></div></div>
		{:else if closed}
			<div class="card card-border bg-base-100 p-6 vstack">
				<h1 class="m-0 text-xl">{view?.session.title ?? tr("Tutoring")}</h1>
				<p class="m-0">{closedText[closed] ?? tr("You were disconnected.")}</p>
				<div class="row">{#if closed === 'replaced' || closed === 'expired'}<button class="btn btn-primary btn-sm" onclick={() => location.reload()}>{tr("Reload")}</button>{/if}<a class="btn btn-sm" href={auth.home()}>{tr("Home")}</a></div>
			</div>
		{:else}
			<p class="muted">{tr("Joining…")}</p>
		{/if}
	</div>
{:else}
	<div class="room">
		<header class="top">
			<button class="btn btn-ghost btn-sm btn-square" onclick={leave} title={tr("Leave the session")} aria-label={tr("Leave the session")}><Icon name="arrow-left" size={18} /></button>
			<div class="min-w-0 grow">
				<h1 class="m-0 text-base truncate">{view.session.title}</h1>
				<p class="small muted m-0 truncate">{tr("{0} · {1} · {2} here", [view.session.classroom_name, view.teachers.map((t) => t.name + (t.role === 'coteacher' ? ' (co-teacher)' : '')).join(', '), view.online])}{#if teacher && view.waiting}{tr(" · {0} waiting", [view.waiting])}{/if}{#if view.session.broadcaster_id}{tr(" · {0} is broadcasting", [broadcasterName(view)])}{/if}</p>
			</div>
			{#if socketStatus === 'reconnecting'}<span class="badge badge-soft warn" role="status">{tr("Reconnecting…")}</span>{/if}
			{#if !closed && (media.state === 'reconnecting' || media.state === 'error' || media.state === 'disconnected')}<span class="badge badge-soft warn" role="status">{tr("Video is reconnecting")}</span>{/if}
			{#if media.forceRelay}<span class="badge badge-soft" title={tr("Opened with ?relay=1: video goes only through the relay on port 443")}>{tr("Relay only")}</span>{/if}
			{#if live}<span class="badge badge-soft danger">{tr("● Live")}</span>{:else if view.session.status === 'open'}<span class="badge badge-soft">{view.session.scheduled_at ? tr("Starts {0}", [new Date(view.session.scheduled_at).toLocaleTimeString(localeTag(), { hour: '2-digit', minute: '2-digit' })]) : tr("Not started")}</span>{/if}
			{#if view.recording}<span class="badge badge-error gap-1" role="status" title={tr("Only the presenter’s screen and voice are recorded")}>{view.recording.status === 'paused' ? tr("❚❚ Recording paused") : tr("● Recording")}</span>{/if}
			{#if teacher && live}
				{#if recordingHere && recorder}
					<button class="btn btn-sm" onclick={() => recorder?.pause(recorder.state !== 'paused')}>{recorder.state === 'paused' ? tr("Resume") : tr("Pause")}</button>
					<button class="btn btn-sm btn-error" disabled={recorder.state === 'stopping'} onclick={() => recorder?.stop()}>{recorder.state === 'stopping' ? tr("Saving…") : tr("Stop recording")}</button>
				{:else if view.recording}
					<span class="small muted">{tr("Recorded by {0}", [view.recording.started_by_name])}</span>
				{:else}
					<button class="btn btn-sm" disabled={recorder?.state === 'starting'} onclick={startRecording} title={tr("Records the presenter’s screen and voice, in this browser")}>{tr("Record")}</button>
				{/if}
			{/if}
			<label class="sr-only" for="layout">{tr("Layout")}</label>
			<select id="layout" class="select select-sm w-auto" value={layout} onchange={(e) => (lead ? settings({ layout: e.currentTarget.value }) : (myLayout = e.currentTarget.value as TutoringSession['layout']))} title={lead ? tr("What students see") : tr("Your own view, until the teacher changes it")}>
				{#each LAYOUTS as l (l.id)}<option value={l.id}>{tr(l.label)}</option>{/each}
			</select>
			{#if lead}
				{#if view.session.status === 'open'}<button class="btn btn-primary btn-sm" onclick={start}>{tr("Start session")}</button>{/if}
				<button class="btn btn-error btn-sm" onclick={end}>{tr("End")}</button>
			{/if}
		</header>
		<DeviceCheck bind:open={checking} canPublish={teacher || media.canMic || media.canCamera || media.canScreen} onsave={(c) => media.useDevices(c)} />

		{#if !admitted || (!teacher && !live)}
			<div class="center-screen">
				<div class="card card-border bg-base-100 p-6 vstack">
					<p class="m-0">{admitted ? tr("You’re in. The session starts when the teacher starts it.") : tr("Waiting for the teacher to let you in…")}</p>
					<div><button class="btn btn-sm" onclick={() => (checking = true)}>{tr("Check your sound and devices")}</button></div>
				</div>
			</div>
		{:else}
			<div class="body" class:docked={panelOpen && placed.mode === 'docked'} style:--panel-w="{placed.width}px">
				<main class="stage">
					{#if !teacher && (!media.canMic && !media.canCamera && !media.canScreen)}<p class="small muted m-0">{tr("Your teacher hasn’t allowed you to share anything yet.")}</p>{/if}
					{#if !teacher && media.tiles.some((t) => t.local && t.backstage)}<p class="small m-0"><span class="badge badge-soft">{tr("Your teachers can see what you share")}</span></p>{/if}
					{#if sidelined}<p class="small muted m-0">{tr("{0} is broadcasting; your microphone still reaches everyone.", [broadcasterName(view)])}</p>{/if}
					{#if !teacher && view.session.groups_open}
						<div class="alert alert-soft py-2" class:alert-info={!!group} role="status">
							{#if group}
								<span class="flex-1">{tr("You’re in")} <strong>{group.name}</strong>{#if view.group_mates?.length}{tr(" with {0}", [view.group_mates.map((m) => m.name).join(', ')])}{/if}{tr(". Only your group sees and hears you here.")}</span>
								<button class="btn btn-sm" class:btn-warning={helpAsked} onclick={() => help(!helpAsked)}>{helpAsked ? tr("Cancel the call") : tr("Ask for help")}</button>
							{:else}
								<span>{tr("The class is in groups; your teacher will put you in one.")}</span>
							{/if}
						</div>
					{/if}
					{#if closingIn !== null}<p class="alert alert-soft alert-warning py-2 m-0" role="timer">{tr("Groups close in {0} s", [closingIn])}</p>{/if}
					{#if !teacher && view.session.groups_choose && view.groups.length && !group}
						<div class="card card-border bg-base-100 p-3 vstack gap-2">
							<p class="m-0 font-semibold">{tr("Choose your group")}</p>
							<div class="row flex-wrap gap-2">
								{#each view.groups as g (g.id)}<button class="btn btn-sm" class:btn-primary={view.me.group === g.id} onclick={() => choose(g.id)}>{g.name} <span class="muted">({g.size})</span></button>{/each}
							</div>
						</div>
					{/if}
					{#if group}
						<h2 class="m-0 text-sm">{teacher ? tr("Visiting {0}", [group.name]) : group.name}</h2>
						{#if groupTiles.length}
							<div class="grid-view">{#each groupTiles as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>
						{:else}
							<div class="empty small">{media.canMic || media.canCamera ? tr("Nobody has turned on a camera here yet. Turn on your microphone to talk with your group.") : tr("Your group is here. Use the chat to work together.")}</div>
						{/if}
						<h2 class="m-0 text-sm">{tr("The main room")}</h2>
					{/if}
					{#if view.recording && isBroadcaster(view)}<p class="alert alert-soft alert-error py-2 m-0" role="status">{tr("You’re presenting: your screen and voice are being recorded.")}</p>{/if}
					{#if media.needsClick}<button class="btn btn-primary" onclick={() => media.startAudio()}>{tr("Click to hear the session")}</button>{/if}
					{#if roomScreen.screen}<RoomScreen kind="tutoring" roomId={view.session.id} screen={roomScreen.screen} control={teacher} onchange={(sc) => (roomScreen.screen = sc)} />{/if}
					<div class="main-room" class:mini={!!group}>
					{#if boardShown}
						<!-- The board with the broadcast, as the layout says (TS-FR-67). -->
						{#snippet wb()}<div class="board-box"><Whiteboard {board} client={boardClient} teacher={teacher} title={tr("{0} whiteboard", [view!.session.title])} /></div>{/snippet}
						{#if layout === 'spotlight'}
							{@render wb()}
							{#if broadcast.length}<div class="thumbs">{#each broadcast as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>{/if}
						{:else}
							<div class={layout === 'side' ? 'side-by-side' : 'grid-view'}>
								{@render wb()}
								{#each layout === 'side' ? (main ? [main] : []) : broadcast as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}
							</div>
							{#if layout === 'side' && others.length}<div class="thumbs">{#each others as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>{/if}
						{/if}
					{:else if !main}
						<div class="empty">{isBroadcaster(view) ? tr("Share a screen or camera; everyone will see it here.") : tr("{0} isn’t sharing anything yet.", [broadcasterName(view)])}{media.state === 'error' ? ' ' + media.error : ''}</div>
					{:else if layout === 'spotlight'}
						<TrackView tile={main} big onstop={main.local ? () => media.stop(main) : undefined} />
						{#if others.length}<div class="thumbs">{#each others as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>{/if}
					{:else}
						<div class={layout === 'side' ? 'side-by-side' : 'grid-view'}>{#each broadcast as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>
					{/if}
					</div>
					{#if teacher}
						<StageGrid {media} />
						{@const mine = stageTiles.filter((t) => t.local)}
						{#if mine.length}<div class="thumbs">{#each mine as t (t.key)}<TrackView tile={t} onstop={() => media.stop(t)} />{/each}</div>{/if}
					{:else if stageTiles.length}
						<h2 class="m-0 text-sm">{tr("What you share: only your teachers see it")}</h2>
						<div class="thumbs">{#each stageTiles as t (t.key)}<TrackView tile={t} onstop={t.local ? () => media.stop(t) : undefined} />{/each}</div>
					{/if}
					<div bind:this={audioHost} hidden></div>
				</main>

				{#if panelOpen}
					{@const floating = placed.mode === 'floating'}
					{#if !floating}
						<!-- A focusable separator is a widget (WAI-ARIA window splitter). -->
						<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
						<div class="resizer" role="separator" aria-orientation="vertical" aria-label={tr("Panel width")} aria-valuenow={placed.width} aria-valuemin={280} aria-valuemax={640} tabindex="0" onpointerdown={(e) => drag(e, 'width')} onkeydown={(e) => nudge(e, 'width')}></div>
					{/if}
					<aside class="panel bg-base-100" class:floating aria-label={panelTitle[side]}
						style:left={floating ? `${placed.x}px` : undefined} style:top={floating ? `${placed.y}px` : undefined}
						style:width={floating ? `${placed.width}px` : undefined} style:height={floating ? `${placed.h}px` : undefined}>
						<div class="panel-head" role="presentation" onpointerdown={(e) => floating && !(e.target as HTMLElement).closest('button, [role=button]') && drag(e, 'move')}>
							{#if floating}
								<span class="grip" role="button" tabindex="0" title={tr("Drag to move; arrow keys move it too")} aria-label={tr("Move the panel")} onpointerdown={(e) => drag(e, 'move')} onkeydown={(e) => nudge(e, 'move')}><Icon name="grip" size={16} /></span>
							{/if}
							<h2 class="m-0 grow text-sm">{panelTitle[side]}</h2>
							<IconBtn icon={floating ? 'dock' : 'float'} label={floating ? tr("Dock") : tr("Float")} hint={floating ? tr("Dock beside the video") : tr("Float over the video")} class="btn-ghost btn-xs dockbtn" tip="bottom" onclick={() => setDock({ mode: floating ? 'docked' : 'floating' })} />
							<IconBtn icon="x" label={tr("Close")} hint={tr("Close the panel")} class="btn-ghost btn-xs" tip="bottom" onclick={() => (panelOpen = false)} />
						</div>
						<div class="panel-body vstack">
							{#if side === 'chat'}
								<ChatPanel {client} {view} {messages} />
							{:else if side === 'people' && teacher}
								<PeoplePanel {client} {view} />
							{:else if side === 'groups' && teacher}
								<GroupsPanel {client} {view} />
							{:else if side === 'recordings'}
								<RecordingsList {client} {recordings} meId={view.me.user_id} leadOf={(r) => r.lead} onchange={loadRecordings} />
								{#if !recordings.length && !teacher}<p class="small muted m-0">{tr("Your teacher chooses whether students can watch recordings.")}</p>{/if}
							{:else if side === 'slides'}
								<RoomSlides kind="tutoring" roomId={view.session.id} classroomId={view.session.classroom_id} {teacher} screen={roomScreen.screen} onscreen={(sc) => (roomScreen.screen = sc)} />
							{:else if side === 'poll' && teacher}
								<SessionPolls {client} {view} />
							{:else if side === 'poll' && view.session.poll_code}
								{#key view.session.poll_code}<PollTake code={view.session.poll_code} compact />{/key}
							{:else if side === 'poll'}
								<p class="small muted m-0">{tr("The poll has ended.")}</p>
							{:else if side === 'board' && teacher}
								<BoardControls {client} {view} />
							{:else if side === 'resources' && teacher}
								<ResourcesPanel {client} {view} {resources} />
							{:else if side === 'attendance' && teacher}
								<button class="btn btn-sm" onclick={() => act(() => client.download(`/api/sessions/${sid()}/attendance?format=csv`, `attendance-${code}.csv`))}>{tr("Download CSV")}</button>
								<table class="table table-sm"><thead><tr><th>{tr("Name")}</th><th>{tr("Visits")}</th><th>{tr("Minutes")}</th></tr></thead><tbody>
									{#each attendance as a (a.user_id)}<tr><td>{a.name}{#if a.online}{' '}<span class="badge badge-soft ok badge-xs">{tr("here")}</span>{/if}</td><td class="tabular">{a.visits}</td><td class="tabular">{minutes(a.seconds)}</td></tr>{:else}<tr><td colspan="3" class="muted">{tr("Attendance starts when the session does.")}</td></tr>{/each}
								</tbody></table>
							{:else if side === 'settings' && teacher}
								{#if lead && view.session.status === 'open'}
									<h3 class="m-0 text-sm">{tr("Schedule")}{#if view.session.scheduled_at}{' '}<span class="font-normal small muted">· {new Date(view.session.scheduled_at).toLocaleString(localeTag(), { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</span>{/if}</h3>
									<SessionTiming {client} session={view.session} />
								{/if}
								<h3 class="m-0 text-sm">{tr("Joining")}</h3>
								<p class="small m-0">{tr("Code")} <strong class="tabular">{view.session.join_code}</strong> · <a href={link}>{link}</a></p>
								<QrCode text={link} size={140} />
								<label class="row font-normal"><input type="checkbox" class="toggle toggle-sm" checked={view.session.locked} onchange={(e) => settings({ locked: e.currentTarget.checked })} /> {tr("Lock: nobody new can join")}</label>
								<label class="row font-normal"><input type="checkbox" class="toggle toggle-sm" checked={view.session.admit_mode === 'manual'} onchange={(e) => settings({ admit_mode: e.currentTarget.checked ? 'manual' : 'auto' })} /> {tr("Students wait until I admit them")}</label>
								<h3 class="m-0 text-sm">{tr("Chat")}</h3>
								<label class="small" for="chat-mode">{tr("Who can write")}</label>
								<select id="chat-mode" class="select select-sm w-full" value={view.session.chat_mode} onchange={(e) => settings({ chat_mode: e.currentTarget.value })}>{#each CHAT_MODES as m (m.id)}<option value={m.id}>{tr(m.label)}</option>{/each}</select>
								{#if lead}
									<h3 class="m-0 text-sm">{tr("Look")}</h3>
									<select class="select select-sm w-full" aria-label={tr("Look")} value={view.session.look ?? 'classic'} onchange={(e) => settings({ look: e.currentTarget.value })}><option value="classic">{tr("Classic")}</option><option value="cartoon">{tr("Cartoon")}</option></select>
								{/if}
								<label class="small" for="slow">{tr("Slow mode")}</label>
								<select id="slow" class="select select-sm w-full" value={String(view.session.slow_seconds)} onchange={(e) => settings({ slow_seconds: Number(e.currentTarget.value) })}>{#each [0, 10, 30, 60, 120] as n (n)}<option value={String(n)}>{n ? tr("One message every {0} s", [n]) : tr("Off")}</option>{/each}</select>
							{/if}
						</div>
						{#if floating}
							<!-- A focusable separator is a widget (WAI-ARIA window splitter). -->
							<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
							<div class="vresize" role="separator" aria-orientation="horizontal" aria-label={tr("Panel height")} aria-valuenow={placed.h} tabindex="0" onpointerdown={(e) => drag(e, 'height')} onkeydown={(e) => nudge(e, 'height')}></div>
						{/if}
					</aside>
				{/if}
			</div>

			<!-- Everything one does in the room, under the video (D-116). -->
			<div class="toolbar" role="toolbar" aria-label={tr("Session controls")}>
				<div class="group">
					{@render tool('sliders', 'Devices', () => (checking = true), { tip: 'Speakers, microphone and camera' })}
					{#if media.canMic}
						{@render tool(media.micOn ? 'mic' : 'mic-off', media.micOn ? 'Mute' : 'Unmute', () => deviceAct(() => media.setMic(!media.micOn)), { on: media.micOn, pressed: media.micOn, disabled: media.state !== 'connected', tip: media.micOn ? 'Mute your microphone' : 'Turn your microphone on' })}
					{:else}
						{@render tool('mic-off', 'Mic', () => {}, { disabled: true, tip: 'Your teacher hasn’t allowed this' })}
					{/if}
					{#if !sidelined}
						{#if !screenOK}
							<!-- A phone or tablet: its browser can't share the screen (D-117). -->
						{:else if media.canScreen}
							{@render tool('monitor', teacher ? 'Share screen' : 'Share my screen', () => addTrack('screen', () => media.addScreen()), { disabled: media.state !== 'connected' })}
						{:else}
							{@render tool('monitor', 'Screen', () => {}, { disabled: true, tip: 'Your teacher hasn’t allowed this' })}
						{/if}
						{#if media.canCamera}
							<details class="dropdown dropdown-top" ontoggle={(e) => e.currentTarget.open && loadCameras()}>
								<summary class="btn btn-ghost tool" class:btn-disabled={media.state !== 'connected'} title={tr("Add a camera")}><span class="ico"><Icon name="video" size={20} /></span><span class="lbl">{tr("Camera")}</span></summary>
								<ul class="menu dropdown-content z-40 mb-1 w-64 rounded-box border border-base-300 bg-base-100 p-1 shadow">
									<li><button onclick={(e) => { closeMenu(e); addTrack('camera', () => media.addCamera()); }}>{tr("Default camera")}</button></li>
									{#each cameras.filter((c) => c.deviceId) as c (c.deviceId)}<li><button onclick={(e) => { closeMenu(e); addTrack('camera', () => media.addCamera(c.deviceId, c.label || undefined)); }}>{c.label || tr("Camera")}</button></li>{/each}
								</ul>
							</details>
						{:else}
							{@render tool('video-off', 'Camera', () => {}, { disabled: true, tip: 'Your teacher hasn’t allowed this' })}
						{/if}
					{/if}
					{#if !teacher}
						{@render tool('hand', view.me.hand_at ? 'Lower hand' : 'Raise hand', () => hand(!view?.me.hand_at), { warn: !!view.me.hand_at, pressed: !!view.me.hand_at })}
						<ReactionsBar {client} sessionId={view.session.id} teacher={false} />
					{:else}
						<ReactionsBar {client} sessionId={view.session.id} teacher counts={reactions} />
					{/if}
				</div>
				<div class="group panels" aria-label={tr("Panels")}>
					{@render tool('chat', 'Chat', () => show('chat'), { on: panelOpen && side === 'chat', pressed: panelOpen && side === 'chat' })}
					{@render tool('image', 'Slides', () => show('slides'), { on: panelOpen && side === 'slides', pressed: panelOpen && side === 'slides', badge: roomScreen.screen ? 'on' : '' })}
					{#if teacher || view.session.poll_code}
						{@render tool('chart', teacher ? 'Polls' : 'Poll', () => show('poll'), { on: panelOpen && side === 'poll', pressed: panelOpen && side === 'poll', badge: view.session.poll_code ? 'live' : '' })}
					{/if}
					{#if teacher}
						{@render tool('users', 'People', () => show('people'), { on: panelOpen && side === 'people', pressed: panelOpen && side === 'people', badge: view.waiting ? String(view.waiting) : '' })}
						{@render tool('grid', 'Groups', () => show('groups'), { on: panelOpen && side === 'groups', pressed: panelOpen && side === 'groups', badge: view.groups.some((g) => g.help_at) ? 'help' : '' })}
						{@render tool('brush', 'Board', () => show('board'), { on: panelOpen && side === 'board', pressed: panelOpen && side === 'board', badge: view.session.board_open ? 'on' : '' })}
						{@render tool('check-circle', 'Attendance', () => show('attendance'), { on: panelOpen && side === 'attendance', pressed: panelOpen && side === 'attendance' })}
					{/if}
					{@render tool('play', 'Recordings', () => show('recordings'), { on: panelOpen && side === 'recordings', pressed: panelOpen && side === 'recordings' })}
					{#if teacher}
						{@render tool('cloud', 'Resources', () => show('resources'), { on: panelOpen && side === 'resources', pressed: panelOpen && side === 'resources', badge: view.session.auto_off.length ? `${view.session.auto_off.length} off` : '' })}
						{@render tool('settings', 'Settings', () => show('settings'), { on: panelOpen && side === 'settings', pressed: panelOpen && side === 'settings', tip: 'Joining, chat and schedule' })}
					{/if}
				</div>
			</div>
		{/if}
	</div>
{/if}
</div>

<dialog class="modal" open={!!ask} aria-labelledby="ask-h">
	{#if ask}
		<div class="modal-box vstack">
			<h2 id="ask-h" class="m-0 text-lg">{tr("Your teacher asks you to turn on your {0}", [[ask.mic && 'microphone', ask.camera && 'camera', ask.screen && 'screen'].filter(Boolean).join(' and ')])}</h2>
			<p class="m-0 small muted">{tr("Nothing turns on unless you choose it. Your browser will ask for permission.")}</p>
			<div class="modal-action"><button class="btn" onclick={declineAsk}>{tr("Not now")}</button><button class="btn btn-primary" onclick={acceptAsk}>{tr("Turn on")}</button></div>
		</div>
	{/if}
</dialog>

<dialog class="modal" open={offer} aria-labelledby="offer-h">
	{#if offer}
		<div class="modal-box vstack">
			<h2 id="offer-h" class="m-0 text-lg">{tr("The teacher asks you to present to the class")}</h2>
			<p class="m-0 small muted">{tr("Everyone will see and hear what you share until the teacher takes the broadcast back. Nothing turns on until you choose it.")}</p>
			<div class="modal-action"><button class="btn" onclick={() => answerOffer(false)}>{tr("Not now")}</button><button class="btn btn-primary" onclick={() => answerOffer(true)}>{tr("Present")}</button></div>
		</div>
	{/if}
</dialog>

<style>
	.look-root.classic { background: none; }
	.look-root:not(.classic) { min-height: 100dvh; }
	.center-screen { min-height: 100dvh; display: grid; place-items: center; padding: 1rem; }
	.center-screen > :global(*) { width: min(100%, 32rem); }
	/* The room: exactly the screen. The video takes all the width the panel leaves (D-116). */
	.room { position: fixed; inset: 0; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; background: var(--color-base-200); }
	.room > .center-screen { min-height: 0; }
	.top { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; padding: 0.4rem 0.75rem; background: var(--color-base-100); border-bottom: 1px solid var(--color-base-300); }
	.body { position: relative; display: grid; grid-template-columns: minmax(0, 1fr); min-height: 0; }
	.body.docked { grid-template-columns: minmax(0, 1fr) auto var(--panel-w); }
	.stage { min-width: 0; min-height: 0; overflow-y: auto; padding: 0.75rem; display: flex; flex-direction: column; gap: 0.75rem; }
	/* While in a breakout group, the group comes first and the main room shrinks (D-79). */
	.main-room { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.5rem; width: 100%; }
	/* The main video is as big as the window's height allows, with nothing to scroll. */
	.main-room:not(.mini) { max-width: max(16rem, calc((100dvh - 13rem) * 16 / 9)); margin-inline: auto; }
	.main-room.mini { max-width: 22rem; }
	.board-box { min-width: 0; }
	.main-room.mini .empty { aspect-ratio: auto; padding: 0.75rem; }
	.empty { aspect-ratio: 16 / 9; display: grid; place-items: center; text-align: center; padding: 1rem; background: var(--color-base-300); color: var(--color-muted); }
	.thumbs { display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr)); }
	.side-by-side { display: grid; gap: 0.5rem; grid-template-columns: repeat(2, minmax(0, 1fr)); }
	.grid-view { display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(20rem, 1fr)); }

	.resizer { width: 6px; cursor: col-resize; background: var(--color-base-300); touch-action: none; }
	.resizer:hover, .resizer:focus-visible { background: var(--color-primary); outline: none; }
	.panel { display: flex; flex-direction: column; min-height: 0; min-width: 0; border-left: 1px solid var(--color-base-300); }
	.panel.floating { position: fixed; z-index: 30; border: 1px solid var(--color-base-300); box-shadow: 0 12px 40px rgb(0 0 0 / 0.3); }
	.panel-head { display: flex; align-items: center; gap: 0.25rem; padding: 0.35rem 0.5rem 0.35rem 0.75rem; border-bottom: 1px solid var(--color-base-300); }
	.panel.floating .panel-head { cursor: move; touch-action: none; user-select: none; padding-left: 0.25rem; }
	.grip { display: grid; place-items: center; padding: 0.25rem; color: var(--color-muted); }
	.grip:focus-visible { outline: 2px solid var(--color-primary); }
	.panel-body { flex: 1; min-height: 0; overflow-y: auto; padding: 0.75rem; }
	.vresize { height: 8px; cursor: row-resize; touch-action: none; border-top: 1px solid var(--color-base-300); }
	.vresize:hover, .vresize:focus-visible { background: var(--color-primary); outline: none; }

	.toolbar { display: flex; align-items: center; justify-content: center; flex-wrap: wrap; gap: 0.25rem 1rem; padding: 0.35rem 0.75rem; background: var(--color-base-100); border-top: 1px solid var(--color-base-300); }
	.group { display: flex; align-items: center; flex-wrap: wrap; justify-content: center; gap: 0.15rem; }
	.panels { padding-left: 1rem; border-left: 1px solid var(--color-base-300); }
	.tool { height: auto; min-height: 0; flex-direction: column; gap: 0.1rem; padding: 0.3rem 0.5rem; min-width: 4.25rem; font-weight: 400; font-size: 0.72rem; line-height: 1.1; }
	.tool.on { background: color-mix(in oklab, var(--color-primary) 16%, transparent); color: var(--color-primary); }
	.tool.warn { background: color-mix(in oklab, var(--color-warning) 25%, transparent); }
	.ico { position: relative; display: grid; place-items: center; }
	.tbadge { position: absolute; top: -0.45rem; left: 0.9rem; padding: 0 0.25rem; font-size: 0.6rem; line-height: 1rem; white-space: nowrap; background: var(--color-primary); color: var(--color-primary-content); }

	/* Narrow windows: a docked panel slides over the video instead of squeezing it. */
	@media (max-width: 900px) {
		.body.docked { grid-template-columns: minmax(0, 1fr); }
		.body.docked .resizer { display: none; }
		.body.docked .panel:not(.floating) { position: absolute; inset: 0 0 0 auto; width: min(100%, var(--panel-w)); z-index: 20; box-shadow: -8px 0 30px rgb(0 0 0 / 0.25); }
		.tool { min-width: 3.25rem; }
		.tool .lbl { display: none; }
		.panels { padding-left: 0; border-left: 0; }
	}
	/* Phones (D-117): the controls stay on one row that scrolls sideways, and
	   any panel, docked or floating, is a sheet over the lower part of the video. */
	@media (max-width: 640px) {
		.top { padding: 0.3rem 0.5rem; gap: 0.35rem; }
		.top h1 { font-size: 0.95rem; }
		.top > .grow { flex: 1 1 0; }
		.stage { padding: 0.5rem; gap: 0.5rem; }
		.toolbar { flex-wrap: nowrap; justify-content: safe center; overflow-x: auto; gap: 0.5rem; padding: 0.25rem 0.5rem calc(0.25rem + env(safe-area-inset-bottom)); scrollbar-width: none; }
		.group { flex-wrap: nowrap; }
		.tool { min-width: 2.9rem; padding: 0.35rem; }
		.panel, .body.docked .panel:not(.floating) { position: fixed; left: 0 !important; right: 0; top: auto !important; bottom: calc(3.25rem + env(safe-area-inset-bottom)); width: auto !important; height: min(62dvh, 30rem) !important; z-index: 30; border: 0; border-top: 1px solid var(--color-base-300); box-shadow: 0 -10px 30px rgb(0 0 0 / 0.25); }
		.panel.floating .panel-head { cursor: default; }
		.grip, .vresize, .panel :global(.dockbtn) { display: none; }
		.thumbs { grid-template-columns: repeat(auto-fill, minmax(8rem, 1fr)); }
		.grid-view { grid-template-columns: 1fr; }
	}
</style>
