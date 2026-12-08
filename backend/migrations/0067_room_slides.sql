-- Slides in meetings and tutoring sessions (D-170). A room is a meeting or a
-- tutoring session. Its teacher shows one of their presentations (its slides
-- copied in) or an uploaded PDF or PowerPoint file; students may upload their
-- own when the teacher allows it, and present them when the teacher hands
-- them the controls. Everyone in the room follows the slide on its screen.
CREATE SCHEMA deck;

-- A tutoring session's room, registered by its classroom's teacher: tutoring
-- keeps its sessions apart, so the classroom says who may take part. A
-- meeting needs none; its own row says.
CREATE TABLE deck.rooms (
    kind           text NOT NULL CHECK (kind IN ('meeting', 'tutoring')),
    room_id        uuid NOT NULL,
    classroom_id   uuid REFERENCES content.classrooms (id) ON DELETE CASCADE,
    student_decks  boolean NOT NULL DEFAULT false, -- students may upload their own
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, room_id)
);
CREATE INDEX rooms_classroom_idx ON deck.rooms (classroom_id);

CREATE TABLE deck.decks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind         text NOT NULL CHECK (kind IN ('meeting', 'tutoring')),
    room_id      uuid NOT NULL,
    owner_id     uuid REFERENCES auth.users (id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    file_name    text NOT NULL DEFAULT '',
    slides       int  NOT NULL DEFAULT 0 CHECK (slides BETWEEN 0 AND 300),
    ready        boolean NOT NULL DEFAULT false, -- every slide is in
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX decks_room_idx ON deck.decks (kind, room_id);
CREATE INDEX decks_owner_idx ON deck.decks (owner_id);

CREATE TABLE deck.slides (
    deck_id uuid NOT NULL REFERENCES deck.decks (id) ON DELETE CASCADE,
    n       int  NOT NULL CHECK (n BETWEEN 1 AND 300),
    image   bytea NOT NULL,
    text    text NOT NULL DEFAULT '',
    PRIMARY KEY (deck_id, n)
);

-- What's on a room's screen: a deck, its slide, and who turns the slides
-- (empty: the room's teacher).
CREATE TABLE deck.screens (
    kind       text NOT NULL CHECK (kind IN ('meeting', 'tutoring')),
    room_id    uuid NOT NULL,
    deck_id    uuid NOT NULL REFERENCES deck.decks (id) ON DELETE CASCADE,
    slide      int  NOT NULL DEFAULT 1,
    presenter  uuid REFERENCES auth.users (id) ON DELETE SET NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, room_id)
);
CREATE INDEX screens_deck_idx ON deck.screens (deck_id);
CREATE INDEX screens_presenter_idx ON deck.screens (presenter);

-- A meeting deleted (D-149) takes its slides with it.
CREATE FUNCTION deck.forget_meeting() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM deck.decks WHERE kind = 'meeting' AND room_id = OLD.id;
    DELETE FROM deck.rooms WHERE kind = 'meeting' AND room_id = OLD.id;
    RETURN OLD;
END $$;
CREATE TRIGGER meetings_forget_decks AFTER DELETE ON meet.meetings FOR EACH ROW EXECUTE FUNCTION deck.forget_meeting();
