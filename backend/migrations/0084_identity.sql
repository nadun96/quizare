-- Who a person is, in four parts (D-201): the name, for results and teachers;
-- a username nobody else has, also to log in with; an alias, shown instead of
-- the name on leaderboards that don't show names; and a picked avatar.
ALTER TABLE auth.users
    ADD COLUMN username text CHECK (username ~ '^[a-z0-9][a-z0-9._-]{1,38}[a-z0-9]$'),
    ADD COLUMN alias    text CHECK (length(alias) BETWEEN 1 AND 30),
    ADD COLUMN figure   text CHECK (length(figure) BETWEEN 1 AND 8);
CREATE UNIQUE INDEX users_username_key ON auth.users (username);

-- "Amaya Silva" → amaya.silva; a name without Latin letters → user.
CREATE FUNCTION auth.username_base(name text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN length(b) >= 3 THEN b ELSE 'user' END
    FROM (SELECT trim(BOTH '.' FROM left(trim(BOTH '.' FROM regexp_replace(lower(name), '[^a-z0-9]+', '.', 'g')), 28)) AS b) x
$$;

-- Accounts are made in many ways (registering, the school directory, another
-- sign-in, an admin); each gets a username unless it came with one.
CREATE FUNCTION auth.give_username() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    base text;
BEGIN
    IF NEW.username IS NULL AND NEW.status <> 'deleted' THEN
        base := auth.username_base(NEW.name);
        PERFORM pg_advisory_xact_lock(hashtext('username:' || base)); -- two of the same name at once
        IF EXISTS (SELECT 1 FROM auth.users WHERE username = base) OR base = 'user' OR base LIKE 'admin%' THEN
            base := base || '-' || left(replace(NEW.id::text, '-', ''), 8);
        END IF;
        NEW.username := base;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER users_username BEFORE INSERT ON auth.users FOR EACH ROW EXECUTE FUNCTION auth.give_username();

UPDATE auth.users u SET username = CASE WHEN x.n = 1 AND x.base <> 'user' AND x.base NOT LIKE 'admin%' THEN x.base
        ELSE x.base || '-' || left(replace(u.id::text, '-', ''), 8) END
FROM (SELECT id, auth.username_base(name) AS base, row_number() OVER (PARTITION BY auth.username_base(name) ORDER BY created_at, id) AS n
      FROM auth.users WHERE status <> 'deleted') x
WHERE x.id = u.id;

-- Public live links of a quiz session may show aliases.
ALTER TABLE analytics.share_links DROP CONSTRAINT share_links_identify_check;
ALTER TABLE analytics.share_links ADD CONSTRAINT share_links_identify_check
    CHECK (identify IN ('anonymous', 'student_id', 'nickname', 'alias'));
