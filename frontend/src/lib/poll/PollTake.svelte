<script lang="ts">
	import { tr } from '$lib/i18n/i18n.svelte';
	// Taking part in a poll (D-40). No login unless the poll asks for one; the
	// join screen says plainly whether answers are anonymous or named. Used by
	// the poll's own page (/p/CODE) and, compact, beside a tutoring session's
	// broadcast (D-86).
	import { onDestroy } from 'svelte';
	import { ApiError } from '$lib/api';
	import { auth, loginUrl } from '$lib/session.svelte';
	import { pollClient } from '$lib/poll/client';
	import { hasAnswer } from '$lib/poll/meta';
	import PollInput from '$lib/poll/PollInput.svelte';
	import '@fontsource-variable/fredoka';
	import '$lib/poll/toon.css';
	import { lookAttrs } from '$lib/look.svelte';
	import Leaderboard from '$lib/poll/Leaderboard.svelte';
	import Whiteboard from '$lib/board/Whiteboard.svelte';
	import { BoardState, type BoardEvent } from '$lib/board/strokes.svelte';
	import PollResults from '$lib/poll/PollResults.svelte';
	import StageView from '$lib/poll/StageView.svelte';
	import MySubmission from '$lib/poll/MySubmission.svelte';
	import FeedbackNote from '$lib/poll/FeedbackNote.svelte';
	import { nextCheck, type Feedback } from '$lib/poll/feedback';
	import { describeKey, fmtPoints, groupRanks, ordinal, secondsLeft } from '$lib/poll/scoring';
	import type { PollAnswer, PollKey, PollQuestion, PollScore, PublicPoll } from '$lib/poll/types';
	import { LiveSocket } from '$lib/socket';
	import EmptyState from '$lib/ui/EmptyState.svelte';
	import Icon from '$lib/ui/Icon.svelte';
	import Skeleton from '$lib/ui/Skeleton.svelte';
	import { flyIn, scaleIn } from '$lib/ui/motion';
	import { toast } from '$lib/ui/toast.svelte';

	let { code: rawCode, compact = false }: { code: string; compact?: boolean } = $props();
	const code = $derived((rawCode ?? '').toUpperCase());
	let v = $state<PublicPoll | null>(null);
	let notFound = $state(false);
	let notOpen = $state(false);
	let joinError = $state('');
	let joining = $state(false);
	let answers = $state<Record<string, PollAnswer>>({});
	let saving = $state<Record<string, 'saving' | 'saved' | 'error'>>({});
	let nickname = $state('');
	let chosenGroup = $state('');
	let board = $state<'groups' | 'people'>('groups');
	// Keys and scores that came with this participant's own answers (D-42);
	// the shared live update only carries keys revealed to everyone.
	let ownKeys = $state<Record<string, PollKey>>({});
	let ownScores = $state<Record<string, PollScore>>({});
	// AI feedback on this participant's answers (D-182), asked for again while some is on its way.
	let feedback = $state<Record<string, Feedback>>({});
	async function loadFeedback() {
		try {
			feedback = await pollClient.feedback(code);
		} catch {
			feedback = { ...feedback }; // try again at the next check
		}
	}
	$effect(() => {
		const wait = nextCheck(feedback);
		if (wait === null) return;
		const t = setTimeout(loadFeedback, wait * 1000);
		return () => clearTimeout(t);
	});
	// Held feedback comes with the right answer.
	$effect(() => {
		if (Object.entries(feedback).some(([q, f]) => f.status === 'held' && v?.keys?.[q])) loadFeedback();
	});
	let clockOffset = 0; // server time minus local time
	let now = $state(Date.now());
	let socket: LiveSocket | null = null;
	// Whiteboard (V2-09): shown above the questions while the teacher shows it.
	const wb = new BoardState();
	const wbClient = {
		add: (s: Parameters<typeof pollClient.boardAdd>[1]) => pollClient.boardAdd(code, s),
		erase: (ids: number[], gesture?: string) => pollClient.boardErase(code, ids, gesture)
	};
	let wbLoaded = $state(false);
	async function loadBoard() {
		try {
			wb.fetching();
			wb.load(await pollClient.board(code));
			wbLoaded = true;
		} catch {
			/* shown again on the next update */
		}
	}
	$effect(() => {
		if (v?.board_open && v.joined && !wbLoaded) loadBoard();
		if (!v?.board_open) wbLoaded = false;
	});

	function personal(view: PublicPoll) {
		ownKeys = { ...(view.keys ?? {}) };
		ownScores = { ...(view.scores ?? {}) };
		clockOffset = view.server_time - Date.now();
	}
	async function refresh() {
		try {
			const view = await pollClient.view(code);
			v = view;
			answers = { ...(view.answers ?? {}) };
			feedback = view.feedback ?? {};
			personal(view);
			notOpen = notFound = false;
		} catch (e) {
			if (e instanceof ApiError && e.status === 404) notFound = true;
			else if (e instanceof ApiError && e.code === 'poll_not_open') notOpen = true;
		}
	}

	$effect(() => {
		if (!code || !auth.loaded) return;
		refresh();
		socket = new LiveSocket('/ws/polls/' + encodeURIComponent(code));
		socket.onMessage = (m) => {
			if (m.type === 'deleted') {
				notFound = true;
				v = null;
				return;
			}
			if (m.type === 'board') {
				if (wb.apply(m as unknown as BoardEvent)) loadBoard();
				return;
			}
			if (m.type !== 'update') return;
			const u = m as unknown as PublicPoll;
			if (!v || notOpen || v.status !== u.status) {
				if (u.status !== 'draft') refresh(); // personal view (answers, joined) after a status change
				else notOpen = true;
				return;
			}
			const revealed = Object.keys(u.keys ?? {}).some((k) => !ownScores[k] && v?.answers?.[k]);
			v = { ...v, ...u, joined: v.joined, identified: v.identified, answers: v.answers, me: v.me, me_key: v.me_key, nickname: v.nickname, scores: v.scores,
				my_group: v.my_group, captain: v.captain, group_answers: v.group_answers,
				// Left out of an update when it's gone: not kept from before.
				stage: u.stage, presentations: u.presentations };
			clockOffset = u.server_time - Date.now();
			// Own rank (outside the shared top 10) and newly revealed scores
			// come from the personal view, fetched at most every few seconds.
			if (v.scoring && v.joined && (revealed || v.leaderboard_mode === 'everyone')) scoresSoon();
			// Teammates' answers and captaincy come from the personal view too.
			else if (v.joined && teamPlay) scoresSoon();
		};
		// Board events missed while disconnected: reload the board on reconnect (D-52).
		let wasOpen = false;
		socket.onStatus = (c) => {
			if (c && wasOpen && wbLoaded) loadBoard();
			wasOpen ||= c;
		};
		socket.open();
		return () => socket?.close();
	});
	onDestroy(() => socket?.close());

	let scoreTimer: ReturnType<typeof setTimeout> | null = null;
	function scoresSoon(delay = 3000) {
		if (scoreTimer) return;
		scoreTimer = setTimeout(async () => {
			scoreTimer = null;
			try {
				const view = await pollClient.view(code);
				if (v) v = { ...v, me: view.me, leaderboard: view.leaderboard ?? v.leaderboard, scores: view.scores, my_group: view.my_group, captain: view.captain, group_answers: view.group_answers };
				personal(view);
			} catch {
				/* the next update tries again */
			}
		}, delay);
	}
	// First-answer and captain groups: one answer per group.
	const teamPlay = $derived(!!v?.my_group && (v.group_acceptance === 'first' || v.group_acceptance === 'captain'));
	const myGroup = $derived(v?.groups?.find((g) => g.id === v?.my_group));
	const teamAnswer = (q: PollQuestion) => (teamPlay && !hasAnswer(q, answers[q.id]) ? v?.group_answers?.[q.id] : undefined);
	const blockedByTeam = (q: PollQuestion) => teamPlay && ((v?.group_acceptance === 'captain' && !v.captain) || !!teamAnswer(q));
	const myGroupRank = $derived(v?.group_leaderboard?.find((g) => g.id === v?.my_group));
	const needGroup = $derived(v?.group_mode === 'self' && !!v.groups?.length && !chosenGroup);
	onDestroy(() => scoreTimer && clearTimeout(scoreTimer));
	// Countdown for timed presenter-led questions.
	$effect(() => {
		if (!v?.question_started_at || v.pacing !== 'presenter') return;
		const t = setInterval(() => (now = Date.now()), 250);
		return () => clearInterval(t);
	});
	const left = (q: PollQuestion) => (v?.pacing === 'presenter' ? secondsLeft(v.question_started_at, q.time_limit_sec, now + clockOffset) : null);
	const keyOf = (q: PollQuestion) => v?.keys?.[q.id] ?? ownKeys[q.id];
	const scoreOf = (q: PollQuestion) => ownScores[q.id] ?? v?.scores?.[q.id];

	async function join(identify: boolean) {
		joining = true;
		joinError = '';
		try {
			await pollClient.join(code, identify, nickname.trim(), chosenGroup);
			await refresh();
		} catch (e) {
			joinError = e instanceof ApiError ? e.message : 'Could not join';
		} finally {
			joining = false;
		}
	}

	async function save(q: PollQuestion, a: PollAnswer) {
		answers[q.id] = a;
		saving[q.id] = 'saving';
		try {
			const r = await pollClient.answer(code, q.id, a);
			answers[q.id] = r.value;
			if (r.key) ownKeys[q.id] = r.key;
			if (r.score) ownScores[q.id] = r.score;
			else delete ownScores[q.id];
			if (r.feedback) feedback[q.id] = r.feedback;
			else delete feedback[q.id];
			saving[q.id] = 'saved';
		} catch (e) {
			saving[q.id] = 'error';
			toast(e instanceof ApiError ? (e.fields.value ?? e.message) : tr("Could not save"), 'error');
			if (e instanceof ApiError && (e.code === 'group_answered' || e.code === 'captain_only')) {
				delete answers[q.id];
				scoresSoon(0);
			}
		}
	}
	async function upload(q: PollQuestion, file: Blob, name: string, onProgress: (p: number) => void) {
		saving[q.id] = 'saving';
		try {
			const r = await pollClient.upload(code, q.id, file, name, onProgress);
			answers[q.id] = r.value;
			saving[q.id] = 'saved';
			toast(tr("Uploaded"));
		} catch (e) {
			saving[q.id] = 'error';
			throw e;
		}
	}

	// "After answering" is applied here, to this participant's own view.
	function visibleResult(q: PollQuestion) {
		if (!v?.results?.[q.id]) return undefined;
		if (v.show_results === 'after_answer' && v.status !== 'closed' && !hasAnswer(q, answers[q.id])) return undefined;
		if (v.show_results === 'presenter' && !(v.revealed && v.questions[0]?.id === q.id)) return undefined;
		return v.results[q.id];
	}
	const answeredCount = $derived(v ? v.questions.filter((q) => hasAnswer(q, answers[q.id])).length : 0);
	const requiredLeft = $derived(v ? v.questions.filter((q) => q.required && !hasAnswer(q, answers[q.id])).length : 0);
	const canEdit = (q: PollQuestion) => v?.status === 'open' && left(q) !== 0 && (v.allow_edit || !hasAnswer(q, v.answers?.[q.id])) && !(v.scoring && keyOf(q)) && !blockedByTeam(q);
	// Its look (D-169): cartoon unless the teacher chose classic.
	const la = $derived(lookAttrs(v?.look));
	const classic = $derived(!la.cartoon);
	const myPoints = $derived(Object.values({ ...(v?.scores ?? {}), ...ownScores }).reduce((s, x) => s + x.points, 0));
</script>

<svelte:head>{#if !compact}<title>{tr("{0} · Classroom Quiz", [v ? v.title : tr("Poll")])}</title>{/if}</svelte:head>

<div class="poll-page" class:compact class:toon={!compact} class:classic={classic} data-theme={compact ? undefined : la.theme} style={compact ? undefined : la.style}>
	{#if notFound}
		<div class="narrow"><div class="card card-border bg-base-100"><EmptyState icon="alert" title={tr("No poll with that code")}>{tr("Check the code with your presenter, or")} <a href="/join">{tr("enter it again")}</a>.</EmptyState></div></div>
	{:else if notOpen}
		<div class="narrow center" in:flyIn>
			<div class="pulse-dot mx-auto mb-4" aria-hidden="true"><span></span></div>
			<h1>{tr("Not started yet")}</h1>
			<p class="muted">{tr("This page updates by itself when the presenter opens the poll.")}</p>
		</div>
	{:else if !v}
		<div class="page-container"><Skeleton lines={4} /></div>
	{:else if !v.joined}
		<div class="narrow" in:flyIn>
			<div class="card card-border vstack bg-base-100 p-5 shadow-sm sm:p-7">
				<span class="mx-auto grid size-14 place-items-center rounded-2xl bg-primary/10 text-primary" aria-hidden="true"><Icon name="chart" size={28} /></span>
				<h1 class="center">{v.title}</h1>
				{#if v.scoring && v.status !== 'closed'}
					<div class="privacy"><Icon name="trophy" size={20} /><span><strong>{tr("Answers score points.")}</strong> {v.leaderboard_mode === 'everyone' ? tr("Everyone sees a live leaderboard.") : v.leaderboard_mode === 'presenter' ? tr("The presenter shows the leaderboard.") : tr("Only the presenter sees the scores.")}</span></div>
					{#if v.leaderboard_mode !== 'off'}
						<div>
							<label for="nick">{tr("Nickname for the leaderboard")} <span class="muted font-normal">{tr("(optional)")}</span></label>
							<input id="nick" class="input w-full" maxlength="30" autocomplete="nickname" bind:value={nickname} placeholder={tr("e.g. Quiz Whiz")} />
							{#if auth.user && v.identity !== 'anonymous'}<p class="small muted m-0">{tr("Left empty, the alias from your account is used, if you have one.")}</p>{/if}
							<p class="small muted m-0 mt-1">{tr("Keep it friendly; the presenter can change it.")}</p>
						</div>
					{/if}
				{/if}
				{#if v.group_mode === 'self' && v.groups?.length && v.status !== 'closed'}
					<fieldset class="m-0 border-0 p-0">
						<legend class="font-semibold mb-1">{tr("Choose your group")}</legend>
						<div class="group-pick">
							{#each v.groups as g (g.id)}
								<label class="gopt" class:on={chosenGroup === g.id}>
									<input type="radio" class="sr-only" name="group" value={g.id} bind:group={chosenGroup} />
									<span class="gdot" style:background="var(--cat-{g.color})" aria-hidden="true"></span>
									<span class="min-w-0"><span class="block truncate font-semibold">{g.name}</span><span class="small muted">{g.members} {g.members === 1 ? 'member' : 'members'}</span></span>
								</label>
							{/each}
						</div>
					</fieldset>
				{/if}
				{#if v.status === 'closed'}
					<p class="alert alert-soft alert-warning m-0"><Icon name="info" />{tr("This poll has closed.")}</p>
				{:else if v.identity === 'anonymous'}
					<div class="privacy"><Icon name="eye-off" size={20} /><span><strong>{tr("Anonymous.")}</strong> {tr("Nobody, including the presenter, can see who gave which answer.")}</span></div>
					<button class="btn btn-primary btn-lg w-full" disabled={joining || needGroup} onclick={() => join(false)}>{tr("Join the poll")}<Icon name="arrow-right" size={18} /></button>
				{:else if v.identity === 'identified'}
					<div class="privacy"><Icon name="user" size={20} /><span><strong>{tr("Your name is shown to the presenter")}</strong> {tr("next to your answers. Other participants never see it.{0}", [v.audience === 'classroom' ? tr(" Only students of the class can join.") : ''])}</span></div>
					{#if auth.user}
						<button class="btn btn-primary btn-lg w-full" disabled={joining || needGroup} onclick={() => join(true)}>{tr("Join as {0}", [auth.user.name])}</button>
					{:else}
						<a class="btn btn-primary btn-lg w-full" href={loginUrl('/p/' + code)}>{tr("Log in to join")}</a>
					{/if}
				{:else}
					<div class="privacy"><Icon name="users" size={20} /><span><strong>{tr("Your choice.")}</strong> {tr("Join anonymously, or put your name to your answers for the presenter.")}</span></div>
					<button class="btn btn-primary btn-lg w-full" disabled={joining || needGroup} onclick={() => join(false)}>{tr("Join anonymously")}</button>
					{#if auth.user}
						<button class="btn btn-lg w-full" disabled={joining || needGroup} onclick={() => join(true)}>{tr("Join as {0}", [auth.user.name])}</button>
					{:else}
						<p class="small muted center m-0">{tr("Want your name on your answers?")} <a href={loginUrl('/p/' + code)}>{tr("Log in first")}</a>.</p>
					{/if}
				{/if}
				{#if joinError}<p class="alert alert-soft alert-error m-0" role="alert"><Icon name="alert" />{joinError}</p>{/if}
			</div>
		</div>
	{:else}
		<header class="poll-bar">
			<div class="poll-bar-inner">
				<strong class="truncate">{v.title}</strong>
				{#if v.scoring && (v.me || myPoints > 0)}
					<span class="badge badge-soft badge-primary gap-1 tabular" aria-live="polite"><Icon name="trophy" size={13} />{tr("{0} pts", [fmtPoints(v.me?.score ?? myPoints)])}{#if v.me}{' · '}{ordinal(v.me.rank)}{/if}</span>
				{/if}
				{#if myGroup}
					<span class="badge badge-soft gap-1 max-w-40"><span class="gdot sm" style:background="var(--cat-{myGroup.color})" aria-hidden="true"></span><span class="truncate">{myGroup.name}</span>{#if v.captain}<Icon name="star" size={12} /><span class="sr-only">{tr("(captain)")}</span>{/if}</span>
				{/if}
				<span class="badge badge-soft gap-1" title={v.identified ? tr("Named") : tr("Anonymous")}>{#if v.identified}<Icon name="user" size={13} /><span class="bar-label">{tr("Named")}</span>{:else}<Icon name="eye-off" size={13} /><span class="bar-label">{tr("Anonymous")}</span>{/if}</span>
				{#if v.pacing === 'self' && v.total > 0}<span class="badge badge-soft tabular">{answeredCount} / {v.total}</span>{/if}
			</div>
			{#if v.pacing === 'self' && v.total > 0}<progress class="progress progress-primary bar-progress" value={answeredCount} max={v.total} aria-label={tr("{0} of {1} answered", [answeredCount, v.total])}></progress>{/if}
		</header>

		<main class="content">
			{#if v.status === 'closed'}
				<div class="alert alert-soft alert-info" in:flyIn><Icon name="info" /><span>{tr("This poll has closed. Thanks for taking part!")}</span></div>
			{/if}
			{#if v.stage}<StageView {code} stage={v.stage} meKey={v.me_key} />{/if}
			{#if v.presentations && !compact}<MySubmission {code} closed={v.status === 'closed'} />{/if}
			{#if v.board_open && wbLoaded}
				<section class="card card-border bg-base-100 p-3 shadow-sm sm:p-4" aria-labelledby="wb-h" in:flyIn>
					<h2 id="wb-h" class="m-0 mb-2 flex items-center gap-2 text-base"><Icon name="brush" size={16} />{tr("Whiteboard")}{#if wb.canDraw}<span class="badge badge-soft badge-success badge-sm">{tr("you can draw")}</span>{/if}</h2>
					<Whiteboard board={wb} client={wbClient} title={tr("{0} whiteboard", [v.title])} />
				</section>
			{/if}
			{#if v.pacing === 'presenter' && v.status === 'open'}
				<p class="small muted center m-0">{tr("Question {0} of {1} · the presenter moves everyone on", [v.current_index + 1, v.total])}</p>
			{/if}
			{#each v.questions as q, i (q.id)}
				{@const result = visibleResult(q)}
				{@const secs = left(q)}
				{@const k = keyOf(q)}
				{@const sc = scoreOf(q)}
				{@const ta = teamAnswer(q)}
				<section class="card card-border bg-base-100 p-4 shadow-sm sm:p-6" in:flyIn={{ x: v.pacing === 'presenter' ? 30 : 0, y: v.pacing === 'presenter' ? 0 : 8, duration: 240 }}>
					<div class="mb-2 flex items-center gap-2 small">
						{#if v.pacing === 'self'}<span class="q-num">{i + 1}</span>{/if}
						{#if q.required}<span class="badge badge-soft badge-sm">{tr("required")}</span>{/if}
						{#if v.scoring && q.points && !k}<span class="badge badge-soft badge-sm tabular">{tr("{0} pts", [fmtPoints(q.points)])}</span>{/if}
						{#if secs !== null && !k}<span class="timer tabular" class:low={secs <= 5} role="timer" aria-live={secs <= 5 ? 'assertive' : 'off'}><Icon name="clock" size={14} />{secs === 0 ? tr("Time's up") : secs + 's'}</span>{/if}
						<span class="spacer"></span>
						{#if saving[q.id] === 'saving'}<span class="muted flex items-center gap-1"><span class="loading loading-spinner loading-xs"></span>{tr("Saving…")}</span>
						{:else if saving[q.id] === 'error'}<span class="text-error flex items-center gap-1"><Icon name="alert" size={14} />{tr("Not saved")}</span>
						{:else if hasAnswer(q, answers[q.id])}<span class="text-success flex items-center gap-1" in:scaleIn><Icon name="check" size={14} />{tr("Saved")}</span>{/if}
					</div>
					{#if ta}<p class="team-note small m-0 mb-2"><Icon name="users" size={14} /><span><strong>{ta.by || tr("A teammate")}</strong> {tr("answered for your group.")}</span></p>
					{:else if teamPlay && v.group_acceptance === 'captain' && !v.captain && v.status === 'open'}<p class="team-note small m-0 mb-2"><Icon name="star" size={14} /><span>{tr("Your captain answers for the group. Talk it through together!")}</span></p>{/if}
					<PollInput question={q} value={answers[q.id] ?? ta?.value} disabled={!canEdit(q)} onchange={(a) => save(q, a)} upload={(f, n, p) => upload(q, f, n, p)} />
					{#if feedback[q.id]}<FeedbackNote feedback={feedback[q.id]} />
					{:else if q.ai_feedback && !hasAnswer(q, answers[q.id]) && v.status === 'open'}<p class="small muted m-0 mt-2">{tr("You get AI feedback on this answer: it’s sent to an AI service, without your name.")}</p>{/if}
					{#if !v.allow_edit && hasAnswer(q, v.answers?.[q.id]) && v.status === 'open'}<p class="small muted m-0 mt-2">{tr("Answers can't be changed in this poll.")}</p>{/if}
					{#if k}
						<div class="feedback" class:right={sc?.correct} class:wrong={sc && !sc.correct} in:scaleIn>
							{#if sc}
								<Icon name={sc.correct ? 'check-circle' : 'alert'} size={18} />
								<span><strong>{sc.correct ? tr("Correct!") : sc.points > 0 ? tr("Partly right") : tr("Not quite")}</strong> {tr("+{0} points", [fmtPoints(sc.points)])}{#if !sc.correct}<span class="block small">{tr("Answer: {0}", [describeKey(q, k)])}</span>{/if}</span>
							{:else}
								<Icon name="info" size={18} /><span><strong>{tr("Answer:")}</strong> {describeKey(q, k)}</span>
							{/if}
						</div>
					{/if}
					{#if result}
						<div class="results-box" in:flyIn>
							<p class="small font-semibold m-0 mb-2 flex items-center gap-1"><Icon name="chart" size={14} />{tr("Results so far")}</p>
							<PollResults question={q} {result} toon={!compact && !classic} />
						</div>
					{/if}
				</section>
			{:else}
				<div class="center py-10" in:flyIn>
					<div class="pulse-dot mx-auto mb-4" aria-hidden="true"><span></span></div>
					<p class="muted">{tr("Waiting for the presenter…")}</p>
				</div>
			{/each}
			{#if v.scoring && v.leaderboard_mode === 'everyone' && (v.leaderboard?.length || v.group_leaderboard?.length)}
				{@const groupsOn = !!v.group_leaderboard?.length}
				<section class="card card-border bg-base-100 p-4 shadow-sm sm:p-6" aria-labelledby="lb-h">
					<div class="mb-3 flex flex-wrap items-center gap-2">
						<h2 id="lb-h" class="m-0 flex items-center gap-2 text-lg"><Icon name="trophy" size={18} />{tr("Leaderboard")}</h2>
						<span class="spacer"></span>
						{#if groupsOn}
							<div class="join" role="group" aria-label={tr("Show")}>
								<button class="btn btn-xs join-item" class:btn-primary={board === 'groups'} aria-pressed={board === 'groups'} onclick={() => (board = 'groups')}>{tr("Groups")}</button>
								<button class="btn btn-xs join-item" class:btn-primary={board === 'people'} aria-pressed={board === 'people'} onclick={() => (board = 'people')}>{tr("Individuals")}</button>
							</div>
						{/if}
					</div>
					{#if groupsOn && board === 'groups'}
						<Leaderboard ranks={groupRanks(v.group_leaderboard)} meKey={v.my_group ?? ''} />
						{#if myGroupRank}<p class="small muted m-0 mt-2">{tr("Your group is {0} of {1}.", [ordinal(myGroupRank.rank), v.group_leaderboard?.length])}</p>{/if}
					{:else}
						<Leaderboard ranks={v.leaderboard ?? []} me={v.me ?? null} meKey={v.me_key ?? ''} />
					{/if}
				</section>
			{/if}
			{#if v.pacing === 'self' && v.total > 0 && v.status === 'open'}
				<p class="small center m-0" class:text-success={!requiredLeft} class:muted={!!requiredLeft}>
					{#if requiredLeft}{tr("{0} required question{1} left · answers save as you go", [requiredLeft, requiredLeft === 1 ? '' : 's'])}{:else}<Icon name="check-circle" size={14} /> {tr("Your answers are saved. You can close this page.")}{/if}
				</p>
			{/if}
		</main>
	{/if}
</div>

<style>
	.poll-page { min-height: 70vh; }
	.poll-page.toon { min-height: calc(100dvh - 4rem); }
	/* Beside a tutoring session's broadcast (D-86): no page furniture. */
	.poll-page.compact { min-height: 0; }
	.compact .poll-bar { position: static; backdrop-filter: none; }
	.compact .poll-bar-inner, .compact .content { max-width: none; padding-left: 0; padding-right: 0; }
	.compact :global(.narrow) { max-width: none; }
	.privacy { display: flex; gap: 0.75rem; align-items: flex-start; padding: 0.75rem 0.9rem; border-radius: var(--radius-box); background: var(--color-base-200); }
	.privacy :global(svg) { margin-top: 0.15rem; color: var(--color-primary); flex: none; }
	.poll-bar { position: sticky; top: 4rem; z-index: 4; background: color-mix(in oklab, var(--color-base-100) 92%, transparent); backdrop-filter: blur(8px); border-bottom: 1px solid var(--color-base-300); }
	.poll-bar-inner { display: flex; flex-wrap: wrap; align-items: center; gap: 0.35rem 0.5rem; max-width: 48rem; margin: 0 auto; padding: 0.5rem 1rem; min-height: 3rem; }
	.poll-bar-inner > strong { flex: 1 1 8rem; min-width: 0; }
	@media (max-width: 480px) { .bar-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; } }
	.bar-progress { display: block; height: 0.25rem; border-radius: 0; width: 100%; }
	.content { max-width: 48rem; margin: 0 auto; padding: 1rem; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; }
	.q-num { width: 1.6rem; height: 1.6rem; border-radius: 999px; display: grid; place-items: center; font-weight: 700; background: var(--color-base-200); }
	.group-pick { display: grid; gap: 0.5rem; grid-template-columns: repeat(auto-fill, minmax(min(9rem, 100%), 1fr)); }
	.gopt { display: flex; gap: 0.6rem; align-items: center; margin: 0; padding: 0.7rem 0.8rem; border-radius: var(--radius-box); border: 1.5px solid var(--color-base-300); cursor: pointer; font-weight: 400; min-height: 3.5rem; }
	.gopt.on { border-color: var(--color-primary); background: color-mix(in oklab, var(--color-primary) 7%, var(--color-base-100)); }
	.gopt:has(input:focus-visible) { outline: 3px solid var(--color-primary); outline-offset: 2px; }
	.gdot { width: 0.9rem; height: 0.9rem; border-radius: 999px; flex: none; display: inline-block; }
	.gdot.sm { width: 0.6rem; height: 0.6rem; }
	.team-note { display: flex; gap: 0.4rem; align-items: center; padding: 0.4rem 0.65rem; border-radius: var(--radius-box); background: var(--color-base-200); }
	.timer { display: inline-flex; align-items: center; gap: 0.25rem; font-weight: 700; padding: 0.1rem 0.5rem; border-radius: 999px; background: var(--color-base-200); }
	.timer.low { background: color-mix(in oklab, var(--color-error) 15%, transparent); color: var(--color-error); }
	.feedback { display: flex; gap: 0.6rem; align-items: flex-start; margin-top: 0.75rem; padding: 0.65rem 0.85rem; border-radius: var(--radius-box); background: var(--color-base-200); }
	.feedback :global(svg) { flex: none; margin-top: 0.1rem; }
	.feedback.right { background: color-mix(in oklab, var(--color-success) 14%, var(--color-base-100)); }
	.feedback.right :global(svg) { color: var(--color-success); }
	.feedback.wrong { background: color-mix(in oklab, var(--color-warning) 16%, var(--color-base-100)); }
	.results-box { margin-top: 1rem; padding-top: 1rem; border-top: 1px dashed var(--color-base-300); }
	.pulse-dot { width: 4rem; height: 4rem; border-radius: 999px; display: grid; place-items: center; background: color-mix(in oklab, var(--color-primary) 12%, transparent); }
	.pulse-dot span { width: 1.1rem; height: 1.1rem; border-radius: 999px; background: var(--color-primary); animation: breathe 1.8s ease-in-out infinite; }
	@keyframes breathe { 50% { transform: scale(1.35); opacity: 0.6; } }
</style>
