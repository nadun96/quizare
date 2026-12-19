# Frontend app

A SvelteKit 2 / Svelte 5 single-page app built with `adapter-static` (ADR-11): no server rendering, no Node process in production. Caddy serves `frontend/build`, with `index.html` as the fallback for client routes.

## Routes

| Route | Who | What |
|-------|-----|------|
| `/`, `/login`, `/register`, `/forgot-password`, `/reset-password`, `/verify-email`, `/account` | everyone | Auth and account (own-data download, self-delete) |
| `/join`, `/j/[code]`, `/c/[code]` | student | Enter a code; QR landing for sessions; classroom enrolment |
| `/attempt/[id]` | student | The live quiz |
| `/my`, `/my/results/[id]` | student | History and released results |
| `/t`, `/t/classrooms/[id]`, `/t/topics/[id]`, `/t/quizzes/[id]` | teacher | Content, CSV import, question editor, preview, settings |
| `/t/sessions/[id]`, `/t/sessions/[id]/projector` | teacher | Live dashboard; full-screen QR |
| `/t/sessions/[id]/results`, `/t/quizzes/[id]/analytics` | teacher | Marking review, analytics, public links, integrity log |
| `/t/polls`, `/t/polls/[id]`, `/t/polls/[id]/present` | teacher | Polls: questions, settings, live results, share; full-screen presenter |
| `/p/[code]` | anyone | Taking part in a poll (login only if the poll asks) |
| `/t/settings` | teacher | Teacher defaults, LLM keys |
| `/t/tutoring` | teacher | Tutoring sessions: create one for a classroom, and the paginated list (D-59); shown only when tutoring is on |
| `/tutor/[code]` | logged in | A tutoring session's room: waiting room, broadcast, people, hands, chat, attendance. Talks to the tutoring service with a bearer token; `livekit-client` loads only here |
| `/dashboard` | student, teacher | Their home (D-99): profile at a glance, four lists (live, coming up, overdue and missed, to do or waiting), each paged, tutoring sessions and their classes |
| `/docs` | admin | These docs (D-100); the API reference at `/api/docs` too |
| (bar) | everyone | A frosted bar; sections in a pill whose highlight slides to the current page; on phones a tab bar along the bottom (D-97). Students' avatar sits in their level ring (`lib/progress`) |
| `/admin` | admin, manager | Users (with role changes, D-101), classes (every classroom, D-101), usage, live activity (D-90), platform settings, audit, storage and clean-up, backups, managers (admins only); a manager sees only the tabs and actions for their features (`lib/staff.ts`) |
| `/r/[token]` | public | Shared results |
| `/live/[token]` | public | Live leaderboards (polls and sessions), full screen (D-45) |
| `/docs/[slug]` | developers | This documentation |

`src/routes/+layout.ts` sets `ssr = false`. Pages guard themselves with `requireRole('teacher')` (`lib/guard.svelte.ts`), which redirects to `/login?next=…`; the server enforces roles regardless. After login or registration, `safeNext` returns the student to the QR page (FR-ACC-06) and only accepts same-site relative paths.

## Libraries (`src/lib`)

| File | Purpose |
|------|---------|
| `api.ts` | `fetch` wrapper: adds `X-Requested-With`, sends cookies `same-origin`, turns errors into `ApiError{status, code, fields}`. `withBusyRetry` retries 503s during login bursts. |
| `session.svelte.ts` | `auth` store (`$state` user, `load`, `logout`, `home`). |
| `socket.ts` | `LiveSocket`: reconnects with exponential backoff (0.5 s, doubling, capped at 10 s, with jitter); pings every 10 s and feeds pongs to the clock. |
| `clock.ts` | `ServerClock`: offset from the fastest round trip; `remaining(deadline)`; `formatDuration`. |
| `answerQueue.ts` | Offline answer queue (UC-03 8a): latest save per question, increasing `seq`, persisted in `localStorage`, flushed on reconnect and every 3 s. 5xx and network errors retry; 4xx drops the save. |
| `proctor.ts` | Browser integrity signals and copy/paste blocking (see [Proctoring](proctoring.md)). |
| `QuestionView.svelte` | Renders all seven types and emits a `Response` on every change. Drag and drop uses SortableJS; essays are debounced. |
| `QuestionEditor.svelte` | Authoring form for all seven types. Keyed by question so switching questions starts a fresh form. Question text and feedback use the rich text editor. |
| `richtext/` | Rich text: `RichTextEditor.svelte` (Tiptap, loaded on first use), `RichText.svelte` (display, with blank inputs placed into the text), `syntax.ts` (the shared Markdown dialect), `render.ts` (Markdown → sanitised HTML) and `plain.ts` (plain text, KaTeX loader). See [Rich text](#rich-text). |
| `board/` | Whiteboard (D-47): `Whiteboard.svelte` (tools, pointer drawing in 200 ms pieces, eraser, undo, PNG), `strokes.svelte.ts` (`BoardState`, drawing, hit-testing, export), `teacher.ts` (teacher API). |
| `paged.svelte.ts`, `urlstate.ts`, `ui/Pager.svelte`, `ui/ListSearch.svelte`, `ui/SortHeader.svelte` | Server pagination for every growing list (D-55). `Paged<T>` asks for one page at a time, keeps page, size, search, sort and filters in the address (`urlState`, with a prefix per list when a page has several), remembers the page size on the device, and falls back to the last page when a link points past the end. `Pager` shows "26–50 of 340" with first, previous, next and last and the rows per page, and nothing under a list that fits on one page unless it was searched (D-62); `ListSearch` searches all pages (300 ms after typing, or on Enter); `SortHeader` sorts a column on the server. |
| `ui/Avatar.svelte`, `account/AccountSecurity.svelte` | Profile picture (or initial) everywhere a person is named to someone allowed to see it; the account page's picture upload and password change (D-49). |
| `ui/IconBtn.svelte` | Icon control with its label: a daisyUI tooltip on hover/focus, or shown text with "Always show button labels" (D-48). |
| `quiz/QuizWorkspace.svelte`, `PoolsEditor.svelte` | The quiz page as a component, used by `/t/quizzes/[id]` and by `/t/bank` for the question bank (D-66; no pools, settings or sessions there). Questions show their category and can be filtered by it (reordering is off while filtered). `PoolsEditor` adds pools from the quiz's or the bank's categories, sets each one's count (or all), and shows how many questions each student gets. |
| `ui/OptionGroup.svelte` | One choice out of a few (D-63): each option an icon and a short label, and only the selected option's hint shown below it. A radio group (arrow keys, Home, End); disabled options say why. `fallback` shows an inherited value as the soft "default" choice. Used by `SettingsEditor`, `PollSettingsForm` and the session dashboard. |
| `SettingsEditor.svelte`, `settingsMeta.ts` | The settings of one level in sections (Starting, Timing, Leaving the quiz, Questions, Marking and feedback, Results, Teams, Enrolment). A closed section shows what applies in one line ("Countdown: 45 s; Start: I press Start"); settings that don't apply right now (the warning count without "Warn first", team marks without teams) are hidden, and keep their value. |
| `ui/RowMenu.svelte` | A row's secondary actions (rename, duplicate, delete) behind one "More" button (D-62). A native `<details>`: closes on a pick, Esc or a click elsewhere, opens upwards near the bottom of the screen, and shows its label with "Always show button labels". Keep the row's main action (Edit, Approve) visible beside it. |
| `words.ts` | `count(n, 'mark')` → "1 mark", "2 marks": the one plural rule, so no screen says "1 marks". |
| `ui/prefs.svelte.ts`, `ui/DisplayMenu.svelte` | Display preferences: our themes or any daisyUI theme (loaded from `/themes/<name>.css` only when chosen), main colour, button labels, text size, motion. |
| `ui/colors.js`, `ui/themes.gen.ts` | Contrast maths shared with `scripts/gen-themes.mjs`; the generated theme list. Regenerate after upgrading daisyUI: `node scripts/gen-themes.mjs`. |
| `LiveLinks.svelte` | Create, copy (with QR), turn off and renew public live leaderboard links (D-45). |
| `SessionTeams.svelte` | Teams on the live dashboard: standings, random or category teams, moving students, captains (D-44). |
| `StudentsPanel.svelte` | A classroom's students with categories: filter chips, search, multi-select, add to or remove from a category (D-41). |
| `SettingsEditor.svelte` + `settingsMeta.ts` | Generic overrides editor showing inherited values. |
| `AnalyticsView.svelte` | Class, question and student analytics tables and the score histogram. |
| `QrCode.svelte` | QR rendered in the browser with `qrcode` (no server CPU). |
| `answerText.ts` | Human-readable responses and keys. |
| `types.ts` | TypeScript shapes of the API JSON. |
| `docs/` | This documentation: page registry, Markdown renderer, lazy Mermaid. |
| `poll/` | Polls: `PollInput` (all 20 inputs; `inputs/` holds rating, slider, Likert, matrix, word cloud, code, file and recorder), `PollResults` (charts and tables), `WordCloud` + `wordcloud.ts` (layout), `PollQuestionEditor`, `PollSettingsForm`, `client.ts` (participant API with the anonymous token); scored polls: `KeyEditor` (correct answer by type), `Leaderboard` (animated ranking, own row pinned; also draws groups), `GroupsPanel` (teacher: form groups, move people, captains) and `scoring.ts` (key clean-up, countdown, answer in words). See [Live polls](polls.md). |
| `ui/` | Shared UI: `Icon` (inline SVG), `Toaster` + `toast.svelte.ts`, `DialogHost` + `confirmDialog()`, `DisplayMenu` + `prefs.svelte.ts` (theme, text size, motion, quiz timer), `StatCounter`, `Skeleton`, `EmptyState`, and `motion.ts` (transitions that switch off for reduced motion). See [Design system](#design-system). |

## Design system

The interface follows the [UX research and design rules](ux-research.md) (D-39).

- **UI kit:** [daisyUI 5](https://daisyui.com) on Tailwind CSS 4. It is CSS only, so it adds no JavaScript to the student page. Tailwind scans only `.svelte`, `.ts` and `.html` files (not the docs Markdown), so only the classes in use are shipped.
- **Themes:** `quiz` (light) and `quiz-dark` are defined in `app.css` with `@plugin 'daisyui/theme'`. Dark follows the OS unless the user picks one under *Display settings*. `theme.test.ts` checks every text and colour pair for WCAG AA contrast, and form-field borders for 3:1.
- **Components:** buttons `btn`, fields `input`/`select`/`textarea`, `card card-border`, `alert alert-soft`, `badge badge-soft`, `tabs tabs-border` with `tab`, `table`, `progress`, `modal`, `toast`, `loading`, `skeleton`. State modifiers set from expressions (`ok`, `warn`, `danger` on a badge or alert) map onto daisyUI's colour variables in `app.css`.
- **Overrides:** daisyUI's own rules sit in nested cascade layers, so the app's overrides (touch heights, field border colour) live in `@layer utilities`. Don't redefine daisyUI's variables (`--border`, `--radius-*`, `--size-*`) for other purposes: `--border` is its border *width*.
- **Layout helpers:** `page-container`, `narrow`, `vstack`, `row`, `spacer`, `auto-grid`, `readable`, `muted`, `small`, `tabular`. These names avoid daisyUI's `stack`, `hero` and similar components and Tailwind's `container`.
- **Status:** state is shown with an icon, text and colour together (`STATE_ICON` in `types.ts`).
- **Cartoon or classic:** *Display settings → Look* (D-188) is kept per device. `auto` leaves each poll, meeting and tutoring session its own look; `cartoon` puts the `toon` class and the cartoon's colours on `<html>`, so `lib/poll/toon.css` styles every page and `lib/ui/toon-app.css` the bar, menus and badges; `classic` turns the cartoon off everywhere. Ask `lookAttrs()` for a page's look, never `poll.look` itself. Printing always uses the classic look.
- **Cards or a list:** (D-189) put `<ViewToggle name="polls" usual="cards" />` in a list's toolbar and read `views.of('polls', 'cards')`. A table turns into cards with `class:as-cards`; give each cell after the first a `data-label`. Tables are cards on phones until the user chooses.
- **Motion:** use `flyIn`, `fadeIn`, `scaleIn` and `slideIn` from `lib/ui/motion.ts` instead of `svelte/transition` directly, so the OS setting and the in-app *Reduce motion* switch both apply. `app.css` also stops CSS animations in both cases.
- **Svelte trims spaces at the edges of blocks.** `{#if x} · y{/if}` renders "· y" glued to what comes before. Write the space explicitly: `{#if x}{' · '}y{/if}` (D-62).
- **Feedback:** `toast()` confirms actions, `await confirmDialog({...})` replaces `window.confirm` (destructive dialogs focus *Cancel* first), and `Skeleton` and `EmptyState` replace "Loading…" and blank lists.

## Rich text

Teachers format question text and predefined feedback in a WYSIWYG editor: headings, bold, italic, underline, strikethrough, inline code, links, bulleted and numbered lists, quotes, code blocks, dividers, tables, inline and display math (KaTeX), blanks for fill-in-the-blank questions, undo and redo. An **MD** button shows the Markdown source. Pictures stay question resources (BR-15), so there is no inline image button.

The text is stored as Markdown in the existing `text` field, with `body.format = "markdown"` (D-38). Plain text (CSV import, older questions) has no format and renders exactly as before. Opening such a question in the editor converts it with every character kept literal, so `5*3*2` stays `5*3*2`.

The dialect (`richtext/syntax.ts`) is GFM plus:

| Syntax | Meaning |
|--------|---------|
| `[[1]]` | A blank, as in the CSV format. In the editor it is a single chip (**+ Blank**, or type `[[1]]`). |
| `++text++` | Underline |
| `$x^2$` | Inline math. Pandoc rule: no space just inside the dollars and no digit after the closing one, so `$5 or $10` stays text. |
| `$$ … $$` | Display math |

Safety: teacher text is shown to students and on public result pages, so `render.ts` escapes raw HTML, drops images, allows only `http(s):` and `mailto:` links (opened with `rel="noopener noreferrer nofollow"`), and passes the result through DOMPurify with a short allowlist. The CSP still forbids inline script on top of that. Tests in `richtext/*.test.ts` cover XSS payloads, round trips through the editor, and blank inputs placed inside formatted text.

## The attempt page

`routes/attempt/[id]/+page.svelte` is the critical path. It:

1. opens `LiveSocket('/ws/attempts/{id}')` and applies every `state` message (falling back to `GET /api/attempts/{id}`);
2. renders by `state`: waiting room, countdown with **Start now** (this tap also requests fullscreen), question, paused, submitted, invalidated;
3. renders timers every 250 ms from server deadlines and the clock offset;
4. saves every change through `AnswerQueue`. **Next** flushes the queue and then calls `advance` with the current question id, which is idempotent;
5. runs `Proctor` while `in_progress`, reporting over the socket or the beacon;
6. warns on `beforeunload` while running.

## Build, size and CSP

- `npm run build` runs `vite build`, then `scripts/precompress.mjs` writes `.br` and `.gz` siblings for Caddy's `precompressed br gzip`.
- Hashed assets in `_app/immutable/` are cached for a year; `index.html` is `no-cache`.
- The student quiz page loads about 62 KB of gzipped JS and 23 KB of gzipped CSS. Mermaid loads only on `/docs`. The Markdown renderer (marked and DOMPurify, about 20 KB) loads only when a question uses formatting, and KaTeX only when it has math. Tiptap loads only in the editor.
- `svelte.config.js` enables Kit's **hash-based CSP**: the one inline boot script gets a `sha256-…` in a `<meta>` CSP, so no other inline script can run even though Caddy's header allows `'unsafe-inline'` (both policies must pass).

## Development

`npm run dev` serves on `:5173` and proxies `/api`, `/ws` and `/beacon` to `QP_BACKEND` (default `http://127.0.0.1:8080`). Keep the browser origin same-site so the `__Host-` cookie and Origin checks work, and set the backend's `QP_BASE_URL` to `http://localhost:5173`.

Checks: `npm run check` (svelte-check, strict TypeScript) and `npm test` (Vitest with jsdom: `src/**/*.test.ts`).
