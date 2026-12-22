# Data model

Migrations live in `backend/migrations/NNNN_*.sql` and are embedded into the binary; `db.Migrate` runs pending ones on startup. **Never edit a migration that has shipped.** Add a new numbered file instead.

| Migration | Creates |
|-----------|---------|
| `0001_init.sql` | `audit` schema (and `pgcrypto`, only on PostgreSQL before 13, for `gen_random_uuid()`) |
| `0002_auth.sql` | `auth.users`, `auth.sessions`, `auth.tokens`, `auth.policy` |
| `0003_settings_content.sql` | `settings.platform`, `settings.teacher`, `content.*` |
| `0004_quiz.sql` | `quiz.quizzes`, `quiz.questions`, `quiz.resources` |
| `0005_live.sql` | `live.sessions`, `live.attempts`, `live.answers`, `live.violations`, `live.events` |
| `0006_eval.sql` | `eval.marks`, `eval.results` |
| `0007_llm.sql` | `llm.keys` |
| `0008_analytics.sql` | `analytics.session_stats`, `analytics.share_links` |
| `0009_poll.sql` | `poll.polls`, `poll.questions`, `poll.participants`, `poll.responses`, `poll.hidden_words`, `poll.files` |
| `0010_categories.sql` | `content.categories`, `content.enrolment_categories` |
| `0016_account.sql` | Profile pictures: `auth.avatars`, `avatar_version` on `auth.users` |
| `0017_board_gesture_idx.sql` | Index on `poll.board_strokes (poll_id, gesture)`: erasing takes a stroke's whole gesture (D-52) |
| `0020_storage.sql` | Storage and backups (D-57): `storage.snapshots` (hourly sizes), `storage.limits`, `storage.backups` (history), `storage.download_links` (single-use, hashed) |
| `0021_flags.sql` | `live.attempts.flagged`: question ids a student flagged to come back to (D-61) |
| `0022_directory.sql` | School sign-in (D-64): `auth.users.auth_source` (`local` or `directory`), `directory_id` (the entry's objectGUID or entryUUID, unique) and `directory_dn`; the `directory` schema with one row of settings, the service account's password sealed like LLM keys |
| `0023_pools.sql` | Question pools (D-66): `quiz.questions.category`; `quiz.quizzes.kind` (`quiz` or `bank`, one bank per teacher, a bank has no topic) and `pools` (rules: source, category, count) |
| `0027_meet_limits.sql` | Meeting limits (D-72): `meet.limits` (one row: people per meeting, open meetings per teacher; 0 is unlimited; defaults 8 and 0) and `meet.meetings.max_people` may be 0 (no size of its own). The meeting whiteboard is kept in memory, not here |
| `0028_tutorials.sql` | Interactive tutorials (D-74): `quiz.quizzes.kind` may be `tutorial` (a hidden quiz holding a tutorial's questions, never listed, started live or pooled); schema `tutorial` with `tutorials` (topic, settings: going back, locking answers, feedback page, end or on release, opens and due dates, draft or published), `pages` (ordered blocks as JSON, question IDs, a checkpoint: none, answered or correct with a try limit), `runs` (one per student: current and furthest page, finished) and `answers` (response, marks, tries, marked or waiting for the teacher, comment) |
| `0029_tutorial_leaving.sql` | Tutorials, phase 2 (D-75): `tutorial.pages.leaving` (allowed, recorded or blocked) and `lock_after`; `tutorial.visits` (per run and page: seconds on it, leaves counted and allowed, time away, leaves forgiven by the teacher's last unlock, locked since), kept by page id so reordering keeps them; `tutorial.answers` gains `method` (key, llm, manual), `ai_feedback`, `ai_marked`, `flagged` and `flag_reason` |
| `0030_presentations.sql` | Presentations (D-76): schema `presentation` with `presentations` (topic, title, draft or published, any slide or in order, download allowed, the file `version` in use, dates), `files` (each uploaded PDF by version, with its slide count), `slides` (per version and number: the JPEG, its size and the slide's text), `viewers` (one per student: current and furthest slide, when they first reached the end) and `views` (seconds per student and slide, self-paced or, later, live) |
| `0031_live_presentations.sql` | Presenting live (D-77): `presentation.lives` (the code to join with, the teacher's slide, how far students may look back, whether they may, started and ended), one open at a time per presentation. Live time goes in `presentation.views` with mode `live` |
| `0032_presentation_analysis.sql` | Presentations against marks (D-78): `presentation.links` (the quizzes and tutorials of its topic it's set beside); `drive.exports.kind` may be `presentation` |
| `0033_oversight.sql` | Live activity (D-90): `oversight.pauses` (new activities paused for everyone, `teacher_id` NULL, or for one teacher, with a reason) |
| `0034_email_change.sql` | Changing one's email (D-98): `auth.users.pending_email`, the new address waiting for its link to be followed; `auth.tokens.purpose` may be `change_email` |
| `0035_mailing.sql` | Email to groups (D-102): `mailing.templates` (name unique ignoring case, subject, body) and `mailing.sends` (what was sent, to whom as `audience` and a label, how many, by whom) |
| `0036_inbox.sql` | Announcements and messages (D-103): `inbox.announcements` (per classroom, deleted with it) and `inbox.announcement_reads`; `inbox.conversations` (one per teacher and student, each side's `read_at`) and `inbox.messages`; `inbox.prefs` (email on unless turned off) |
| `0037_mail_server.sql` | The mail server set in the console (D-104): `mailing.server`, one row (host, port, security, username, the sealed password, from address and name, on or off) |
| `0038_media.sql` | Pictures in rich text (D-113): `media.images` (owner, PNG or JPEG bytes as redrawn, width, height, size) |
| `0039_local_ai.sql` | Local AI models (D-115): `llm.local`, one row (on, the Ollama address, the models teachers may use, the default, and whether teachers without a key use it); `llm.keys.provider` may be `ollama` |
| `0040_scale_trends.sql` | Staying fast and long-term trends (D-119): an index for every foreign key that is looked up or cascaded through (a test keeps it so), indexes on `eval.results.updated_at` and `tutorial.runs.updated_at`; `analytics.student_months` (classroom, month, student: results, sum of percentages, passed, tutorials finished, active days), `analytics.classroom_months` (members, members taking part, sessions, results, sum of percentages, passed, tutorials) and `analytics.rollup_state` (where the roll-up job got to) |
| `0041_insight.sql` | The analysis warehouse (D-120), schema `olap`, owned by `insight` and kept by its loader, with no foreign keys into other schemas: dimensions `olap.classrooms` (name, teacher and their name, archived), `olap.topics` (with module and classroom), `olap.items` (quizzes and tutorials) and `olap.people`; facts `olap.activity` (one row per complete, valid quiz result and per finished tutorial: when, classroom, topic, item, session, student, percentage, passed, minutes) and `olap.answers` (one row per marked question of those results: question type, fraction of its marks, fully right); `olap.load_state` (where the loader got to, and its last daily reconcile) |
| `0042_coteachers.sql` | Co-teachers (D-121): `content.classroom_teachers` (classroom, teacher, invited or active, who invited, when invited and accepted); SQL functions `content.teaches(classroom, user)` (the owner or an active co-teacher) and `content.teaches_topic(topic, user)`, which every "may this teacher work here" check uses; `olap.coteachers` for Explore |
| `0043_grading.sql` | Weighted final results (D-122), schema `grading`: `grading.weights` (classroom, quiz or tutorial, its weight as a percent of the final result, who set it and when); weights needn't add up to 100 |
| `0044_class_pools.sql` | Classroom question pools (D-123): `quiz.quizzes.classroom_id` and kind `pool` (one per classroom, no topic, shared by its teachers); pool rules may take source `class` |
| `0045_loadtest.sql` | The admin's capacity test (D-125): `auth.users.synthetic` marks its virtual accounts (left out of lists, counts and group email; signed in only by the running test); `loadtest.runs` keeps each test's plan and report (the last 20) |
| `0046_sign_in_limits.sql` | Sign-in limits the admin sets (D-126): `auth.policy.network_burst` and `network_per_sec` (sign-ins from one internet address at once, then a second; 600 and 20 by default) and `password_workers` (passwords checked at a time; null: `QP_ARGON2_WORKERS`) |
| `0047_classroom_props.sql` | A classroom's optional details (D-128): `department`, `course_code`, `academic_year`, `semester`, `starts_on`, `ends_on` (its term) and `tags` (GIN-indexed), which the teacher's list filters and groups by |
| `0048_retries.sql` | Retries (D-131): `live.attempts.try` and `superseded_at`; one *current* try per student per session (`attempts_current_key`, partial unique); `eval.results.counts` marks each student's counting result (best valid try, the latest of equals), kept by the `results_recount` trigger; `live.counted(attempt)` tells reports which try to show |
| `0049_question_review.sql` | Reviewing questions (D-132): `quiz.questions.reviewed_at` and `reviewed_by`, set when a teacher marks a question checked and cleared when it changes |
| `0050_class_report.sql` | The class report and what students see (D-140): `grading.report_items` (in the report, weight, highest or lowest mark, level of detail, review minutes) and `grading.result_exceptions` (one student's different level or review time) |
| `0051_groups_report_header.sql` | Polls in the class report, and how a group's mark is worked out (`grading.report_items.group_rule`); groups for mark sheets, the class's or one item's (`grading.groups`, `grading.group_members`); a classroom's report header and footer (`grading.report_headers`) (D-141) |
| `0052_report_weight_fraction.sql` | A class report's weights become fractions of 1 (D-142) |
| `0053_report_logo_colour.sql` | A classroom's reports can carry a logo and its colour, and tint marks by how high they are: `grading.report_headers.logo`, `logo_type`, `accent`, `color_marks` (D-143) |
| `0054_report_colour_bands.sql` | Where a classroom's mark colours change: `grading.report_headers.band_high`, `band_middle` (D-144) |
| `0055_report_color_ranges.sql` | A classroom's own mark colours: `grading.report_headers.color_ranges`, which replaces `band_high` and `band_middle` (D-146) |
| `0056_topic_activities.sql` | Polls and meetings under a topic: `poll.polls.topic_id`, `meet.meetings.topic_id` (D-147); tutoring's own `0012_topic.sql` adds `tutoring.sessions.topic_id` |
| `0057_archive.sql` | Finished activities in the archive: `archived_at` on `live.sessions`, `poll.polls`, `meet.meetings` and `presentation.lives` (D-149); tutoring's own `0013_archive.sql` adds it to `tutoring.sessions` |
| `0058_report_options.sql` | What else a class report shows: `grading.report_options` (D-156) |
| `0059_class_groups.sql` | Classroom groups (D-158): `content.categories.public_name`, `role` and `self_joined` on `content.enrolment_categories`, and `content.group_policy`; the class report's class groups move into them |
| `0060_offline_assignments.sql` | Offline assignments (D-159): `grading.offline_assignments` (in a topic; out of `max_marks`; `mode` individual or group; `due_at`; `released_at`), `grading.offline_marks` (a student's own mark and comment) and `grading.offline_group_marks` (a classroom group's); the gradebook, report and report-group tables accept the kind `offline` |
| `0061_gender_student_ids.sql` | `auth.users.gender` (female, male or empty; used only to balance groups) and a classroom's student ID rule: `content.classrooms.student_id_pattern` (a regular expression IDs must match in full) and `student_id_hint` (an example) (D-162) |
| `0062_report_attended.sql` | `grading.report_options.attended_only`: a report of one session, item, topic or module lists only the students who took part (D-163) |
| `0063_poll_presentations.sql` | Presentations in polls (D-165): `poll.pres_settings` (one a student, poll group or classroom group; uploaded by anyone or the leader; marked out of; audience ratings; instructions), `poll.submissions` (owner, uploader, title, slide count, ready, presented, mark and comment), `poll.submission_slides` (each slide as a JPEG with its text), `poll.submission_ratings` (1–5 from the audience) and `poll.stage` (what's on the screen: a submission, its slide, and the participant controlling it, or none for the teacher); the report tables accept the kind `presentation` |
| `0064_class_presentations.sql` | Group presentations in a classroom (D-166): `grading.pres_tasks` (a classroom's task, optionally in a topic: instructions, uploaded by anyone or the leader, marked out of, ratings, due date), `grading.pres_submissions` (one a classroom group: uploader, title, slide count, ready, slides removed, allowed to present, presented, mark and comment), `grading.pres_slides` (each slide as a JPEG with its text), `grading.pres_ratings` (1–5 from classmates) and `grading.pres_stage` (what's on the classroom's screen: a presentation, its slide, and the student presenting, or none for the teacher) |
| `0065_classroom_icons.sql` | Classroom icons (D-167): `content.classroom_icons` (the icon as a 128×128 JPEG, at most 256 KB) and `content.classrooms.icon_version`, which changes with the icon so browsers can cache it |
| `0066_activity_looks.sql` | How a poll or meeting looks (D-169): `poll.polls.look` and `meet.meetings.look`, `cartoon` or `classic` (polls stay cartoon, meetings classic); tutoring's own `0014_look.sql` adds `tutoring.sessions.look` (classic) |
| `0067_room_slides.sql` | Slides in meetings and tutoring sessions (D-170): the `deck` schema with `deck.rooms` (a tutoring session's classroom, and whether students may upload), `deck.decks` (a room's slide sets: owner, title, slide count, ready), `deck.slides` (each slide as a JPEG with its text) and `deck.screens` (what's on a room's screen: a deck, its slide, and the student presenting, or none for the teacher); deleting a meeting deletes its decks |
| `0068_organisation.sql` | The institution (D-171): the `org` schema with `org.universities`, `org.faculties`, `org.departments` and `org.batches` (each under the one before), `auth.users.department_id` and `batch_id`, `org.course_batches` (the batches a course is taught to) and `content.enrolments.via_batch` (the batch that enrolled a student) |
| `0069_poll_runs.sql` | Poll sessions (D-173): `poll.runs`, each time a poll was open (its number, start and end, counts) and, kept when it ended, a `snapshot` of its questions and each participant's answers and score; polls opened before get one run |
| `0070_peer_review.sql` | Peer-reviewed presentations (D-174): `grading.peer_configs` (a presentation task's criteria with their most marks, how marks combine, what students see and when) and `grading.peer_scores` (each reviewer's marks and comment); the report tables accept the kind `peer` |
| `0071_participation.sql` | Marks for taking part (D-175): `grading.report_items.participation`, the percent of an item's mark every student who took part gets |
| `0072_presentation_polls.sql` | A lecture presentation's polls (D-176): `poll.polls.presentation_id` |
| `0073_gradebook_kinds.sql` | The Results tab weights every marked kind (D-177): `grading.weights` accepts `poll`, `presentation` and `peer` |
| `0084_identity.sql` | Username, alias and avatar (D-201): `username` (unique; a trigger gives one to every new account), `alias` and `figure` on `auth.users`; live links of a quiz session may show aliases |
| `0085_group_figure.sql` | Group avatars (D-203): `figure` on `content.categories`, an emoji shown on the group's colour; polls and quiz teams made from a course group read it from there |
| `0086_tries_count.sql` | Which try counts (D-204): `grading.report_items.pick` may also be `average` or `latest`; with no saved pick the report follows the quiz's `tries_count` setting |
| `0087_self_paced.sql` | Self-paced questionnaires (D-205): `opens_at` and `closes_at` on `live.sessions`; a session with `closes_at` is self-paced and ends at that time |
| `0088_tutorial_tries.sql` | Tutorial tries (D-206): `tries` and `tries_count` on `tutorial.tutorials`; `try` and `superseded_at` on `tutorial.runs`, unique per try, one current run per student |
| `0089_peer_engine.sql` | Peer engine (D-207): `grading.peer_rounds` (an activity's review: criteria, reviews each, who reviews, dates, combine, what students see, how it counts), `grading.peer_allocations` (who reviews what) and `grading.peer_marks` (each review, which the teacher can leave out); function `grading.peer_owners`; D-174's `peer_configs`/`peer_scores` moved in and dropped |
| `0090_peer_answers.sql` | Answer review (D-208): `questions` on `grading.peer_rounds`, kind `poll`; `source_id` and `question_id` on `grading.peer_allocations` with target kinds `participant` and `answer`; `peer_owners` and the delete triggers cover them |
| `0091_peer_contribution.sql` | Contribution and blend (D-209): `self_rating`, `factor_min` (0 to 1, default 0.5) and `factor_max` (1 to 5, default 1.5) on `grading.peer_rounds`; form `contribution` and counts `blend` |
| `0083_presenter_notes.sql` | Presenter notes (D-200): `presentation.notes`, one for each slide number |
| `0082_local_ai_teachers.sql` | The school's AI server for chosen teachers (D-194): `llm.local.selected_only` and `llm.local_teachers` |
| `0081_group_purposes.sql` | Groups under purposes (D-192): `content.group_sets.forming` may be `manual`, `content.group_set_topics` (a purpose attached to topics), and group names unique within a purpose instead of the whole classroom |
| `0080_acting_group_indexes.sql` | Indexes for the foreign keys of 0078 and 0079 |
| `0079_group_sets.sql` | Groups made for an assessment (D-187): `content.group_sets`, `content.categories.set_id` (none: the course's own groups), `content.group_votes`, and `group_set_id` on `grading.offline_assignments` and `grading.pres_tasks` |
| `0078_acting.sql` | An admin opens the platform as a teacher (D-186): `auth.sessions.acting_as` and `acting_until` |
| `0077_one_results_report.sql` | Results and the class report become one (D-184): `grading.weights` is copied into `grading.report_items` where the report had no weights, then dropped; `grading.report_options.show_averages` |
| `0076_poll_feedback.sql` | AI feedback on poll answers (D-182): `poll.questions.ai`, `poll.participants.ai_calls`, `poll.feedback` (one per answer, with its place in the queue) |
| `0075_exam_polls.sql` | Polls as exams (D-181): quizzes take the polls' question types, `quiz.quizzes.source_poll_id`, and `live.answer_files` (files and recordings handed in as answers) |
| `0074_ai_marking.sql` | AI marking in batches and by criteria (D-179, D-180): `eval.marks.ai_wait` and `ai_criteria`, `eval.ai_batches` |
| `0026_drive.sql` | Google Drive (D-71): the `drive` schema with `config` (the platform's Google app, client secret sealed), `connections` (each teacher's refresh token, sealed; results folder; save after each session), `connect_states`, `classroom_files` (file, name, link, how it's shared, the link permission the platform made), `shares` (the per-student permissions the platform made, to take back) and `exports` (results saved, with links or why they failed) |
| `0025_oidc.sql` | Sign-in with OpenID Connect providers (D-70): `auth.identities` (provider, subject and account: one sign-in per provider per account); the `oidc` schema with `providers` (issuer, client ID, client secret sealed like LLM keys, scopes, email claim, allowed domains, who becomes what) and `logins` (sign-ins in progress: state hash, nonce, PKCE verifier, for 10 minutes) |
| `0024_meet.sql` | Meetings (D-69): `meet.meetings` (host, title, unique code, optional classroom that clears when the classroom goes, 2–8 people, `open` or `ended`) and `meet.attendance` (first joined, last seen, number of joins per person) |
| `0019_managers.sql` | Managers (D-56): `auth.managers` (features, who made them a manager and when, last activity), the `manager` role, `audit.events.actor_role` |
| `0018_session_start.sql` | `live.sessions.started_at`: when the teacher started the quiz for everyone (`start_mode = teacher`, D-53) |
| `0015_poll_board.sql` | Whiteboard: `poll.board_strokes`, board access columns on `poll.polls` |
| `0014_live_links.sql` | Share links gain the `live_session` and `live_poll` scopes and `nickname` identification |
| `0013_session_teams.sql` | Session teams: `live.teams`, `team_id`/`captain` on `live.attempts` |
| `0012_poll_groups.sql` | Poll groups: `poll.groups`, `group_id`/`captain` on participants, group settings on `poll.polls`, `created_at` on responses |
| `0011_poll_scoring.sql` | Scored polls: competition settings on `poll.polls`, `key`/`points`/`time_limit_sec` on questions, `nickname` on participants, `score`/`correct`/`elapsed_ms` on responses |

River's own tables (`river_job`, ...) are created by `jobs.Migrate`.

## Content hierarchy

```mermaid
erDiagram
  USERS ||--o{ CLASSROOMS : "teaches"
  CLASSROOMS ||--o{ MODULES : contains
  MODULES ||--o{ TOPICS : contains
  TOPICS ||--o{ QUIZZES : "contains (RESTRICT)"
  QUIZZES ||--o{ QUESTIONS : contains
  QUESTIONS ||--o{ RESOURCES : "images by URL"
  CLASSROOMS ||--o{ ENROLMENTS : has
  USERS ||--o{ ENROLMENTS : "enrols"
```

- Classrooms, modules, topics and questions carry a `settings jsonb` column with sparse overrides; quizzes do too.
- `quiz.questions` stores `body`, `answer_key` and `feedback` as JSONB, plus `marks`, `negative_marks`, `partial_credit` and `settings`. `UNIQUE (quiz_id, code)`. `body.format` is `markdown` for text written in the rich text editor and absent for plain text (CSV import, older questions); it applies to the question text and the predefined feedback.
- `quiz.resources` is `UNIQUE (question_id, role, n)`, with `status` one of `unchecked`, `ok`, `broken`.
- `content.enrolments` is `UNIQUE (classroom_id, user_id)`, with a partial unique index on `(classroom_id, lower(student_number))` for current members (FR-CLS-06).
- `quiz.quizzes.topic_id` is `ON DELETE RESTRICT`: a topic with quizzes cannot be deleted (the API returns 409).

## Live runs

```mermaid
erDiagram
  QUIZZES ||--o{ SESSIONS : "runs as"
  SESSIONS ||--o{ ATTEMPTS : "one per student (BR-01)"
  ATTEMPTS ||--o{ ANSWERS : "per question"
  ATTEMPTS ||--o{ VIOLATIONS : logs
  SESSIONS ||--o{ EVENTS : "integrity log"
  ATTEMPTS ||--o{ MARKS : evaluated
  ATTEMPTS ||--|| RESULTS : totals
  SESSIONS ||--o| SESSION_STATS : aggregates
```

### `live.sessions`

`snapshot jsonb` freezes the quiz at creation: its title, the base effective settings (defaults → platform → teacher), the classroom/module/topic/quiz override layers, and every question including keys. `settings` holds session-level overrides (editable while live). `extension_sec` is the session-wide extension. `released_at` is set by a manual release.

### `live.attempts`

One row per `(session_id, user_id)`.

| Column(s) | Meaning |
|-----------|---------|
| `state` | `waiting`, `admitted`, `in_progress`, `paused`, `submitted`, `invalidated`, `not_started` |
| `countdown_deadline`, `quiz_deadline`, `question_deadline` | Server timestamps |
| `quiz_remaining_ms`, `question_remaining_ms` | Set instead of deadlines while paused |
| `current_index`, `question_order int[]`, `option_orders jsonb` | Position and this student's shuffles |
| `overrides`, `extension_sec` | Student-level settings and extra time |
| `warnings`, `violations`, `disconnected_at`, `invalid_reason` | Proctoring state |
| `flagged` | Question ids the student flagged to come back to; free navigation only, never shown to teachers (D-61) |

The partial index `attempts_due_idx` covers `admitted` and `in_progress` rows for the ticker.

### `live.answers`

Primary key `(attempt_id, question_id)`. `question_id` refers to the **snapshot**, not `quiz.questions`, so editing or deleting a question never orphans answers. `client_seq` makes saves idempotent: an older sequence never overwrites a newer one. `student_number` is copied onto every answer (BR-03).

## Evaluation and LLM

- **`eval.marks`**, primary key `(attempt_id, question_id)`:
  - `method`: `key`, `llm` or `manual`.
  - `status`: `marked`, `pending`, `needs_manual` or `overridden`.
  - Scores: `score`, `max_score`, `fraction`, `correct`.
  - Feedback: `feedback` (predefined), `ai_feedback`, `ai_rationale`, `ai_marked`.
  - Review: `flagged`, `flag_reason`, `overridden_by`.
- **`eval.results`**: attempt totals: `score`, `max_score`, `pct`, `pass_mark_pct`, `passed`, `complete` (no pending or manual marks left) and `invalidated`.
- **`llm.keys`**: `ciphertext`, `nonce`, `wrapped_dek`, `dek_nonce`, `kek_id`, `last4`, `key_version`, `is_default` (at most one per teacher), and the last test result. **There is no plaintext column.**

## Analytics and audit

- `analytics.session_stats`: one JSON document per session (`SessionStats`) and `computed_at`.
- `analytics.share_links`: `token_hash` (SHA-256 of a 128-bit token), `scope` (`session` or `quiz`), `views text[]`, `identify`, `show_answers`, `expires_at`, `revoked_at`.
- `audit.events`: actor, action, target and details JSON. Written inside the transaction of the action (mark overrides, reinstatements, status changes, key changes, releases, share links).
- `live.events`: the per-session integrity timeline shown to teachers (`joined`, `admitted`, `started`, `paused`, `resumed`, `extended`, `violation`, `reinstated`, `reopened`, `question_timed_out`, `submitted`, `session_ended`, `results_released`, ...).

## Student categories

`content.categories` holds a classroom's labels (name unique per classroom and purpose, case-insensitive; `color` is a slot 1–8 of the categorical palette). `content.enrolment_categories` links enrolments to categories, so a student can be in several and removing a student from the classroom keeps the history. Both cascade from the classroom. See D-41.

These are the classroom's groups (D-158). `content.categories.public_name` is the name the group's leader chose for everyone to see (unique per classroom and purpose, case-insensitive). `content.enrolment_categories.role` is `member`, `leader` (at most one a group) or `assistant`; `self_joined` marks a group the student chose. `content.group_policy` (one row a classroom) says whether students may choose groups, between `opens_at` and `closes_at`, at most `max_per_student` each, and at most `max_size` to a group. Quiz teams, poll groups and tutoring breakouts made from them take the public name, and the leader becomes the captain. The class report's class groups are these groups.

Groups are kept by purpose (D-192). `content.group_sets` is a purpose of the classroom ("Lab work"), and `content.categories.set_id` puts a group under one; none is the general groups. `content.group_set_topics` attaches a purpose to topics: activities there are offered its groups first. Any number of activities can use the same purpose (`group_set_id` on offline assignments and presentation tasks; polls, quiz teams and tutoring breakouts copy its groups when made).

## Polls

`poll.polls` holds the settings (`identity`, `audience`, `pacing`, `show_results`, `allow_edit`), the status and, for presenter pacing, `current_index` and `revealed`. A check constraint makes classroom-only polls identified. `poll.participants` has **either** a `user_id` (identified) **or** a `token_hash` (anonymous), never both, unique per poll. `poll.responses` has one JSON value per participant and question, with `hidden` for moderation; `poll.hidden_words` hides words from word clouds. `poll.files` stores uploads as `bytea` (12 MB cap per row). Everything cascades from the poll. See [Live polls](polls.md).

Scored polls (D-42) add `scoring`, `speed_bonus`, `leaderboard`, `show_answers`, `names`, `answers_revealed` and `question_started_at` to `poll.polls`; an answer `key` (JSON, never sent to participants before it is revealed), `points` and `time_limit_sec` to `poll.questions`; `nickname` to `poll.participants`; and to `poll.responses` the stored `score`, `correct` and `elapsed_ms` (time from the question appearing, for the speed bonus). Scores are stored when an answer is saved and recomputed when a key, points or the scoring settings change.

Groups (D-43): `poll.groups` (name unique per poll, case-insensitive; `color` 1–8; `category_id` when formed from a classroom category; at most 50 per poll). `poll.participants.group_id` (set to NULL when the group is deleted) and `captain`, with a partial unique index so a group has at most one captain. `poll.polls` gains `groups`, `group_acceptance` and `group_calc`; `poll.responses.created_at` records when an answer was first given, for "the group's first answer". Group scores aren't stored: they are combined from member scores when the leaderboard is computed, so changing the acceptance or calculation applies at once.

The whiteboard (D-47) stores each mark in `poll.board_strokes`: tool, colour, size, `points` (x,y pairs on a 1600×900 board), optional text, a `gesture` id that joins the pieces of one pen line, and the participant who drew it (NULL for the teacher; cascades when the participant or poll goes). `poll.polls` gains `board_open`, `board_mode` and the `board_groups`/`board_participants` allowed to draw in `selected` mode. At most 20,000 strokes per board.

## Deletion and anonymisation

- **User delete** (admin or self) rewrites the user's email to `deleted+<id>@invalid`, name to "Deleted user" and password to `!`, and removes their sessions and tokens. Attempts, answers and results stay for the teacher (D-04).
- **Quiz delete** archives the quiz instead if any session ran it (BR-16).
- **Classroom delete** is refused if any session ran in it (D-11).
