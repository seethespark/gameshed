-- Usage and errors (specs/usage.md, spec.md §7, docs/data-design.md). Written constantly and never
-- edited by people, so none of these is logged.

-- A child's visit must not be matched by time against their session, so nothing finer than the UK
-- day is kept of when a visit or a fault was.
CREATE FUNCTION keep_the_day_only() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
  _day timestamptz := date_trunc('day', now(), 'Europe/London');
BEGIN
  IF TG_OP = 'INSERT' THEN
    NEW.created_at := _day;
  ELSE
    NEW.created_at := OLD.created_at;
  END IF;
  NEW.updated_at := _day;
  RETURN NEW;
END $$;

CREATE TABLE play_visit (
  play_visit_id      uuid CONSTRAINT play_visit_pk PRIMARY KEY,
  game_id            uuid NOT NULL CONSTRAINT play_visit_game_fk REFERENCES game (game_id),
  build              text NOT NULL CONSTRAINT play_visit_build_ck CHECK (char_length(build) <= 40),
  audience           text NOT NULL CONSTRAINT play_visit_audience_ck CHECK (audience IN ('visitor', 'player', 'child')),
  account_id         uuid CONSTRAINT play_visit_account_fk REFERENCES account (account_id),
  visited_on         date NOT NULL,
  active_seconds     integer NOT NULL DEFAULT 0 CONSTRAINT play_visit_active_ck CHECK (active_seconds BETWEEN 0 AND 43200),
  ready_milliseconds integer CONSTRAINT play_visit_ready_ck CHECK (ready_milliseconds BETWEEN 1 AND 600000),
  had_error          boolean NOT NULL DEFAULT false,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  CONSTRAINT play_visit_only_players_ck CHECK (account_id IS NULL OR audience = 'player')
);
CREATE INDEX play_visit_visited_on_ix ON play_visit (visited_on);
CREATE INDEX play_visit_account_ix ON play_visit (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX play_visit_game_ix ON play_visit (game_id);
CREATE TRIGGER play_visit_day_only BEFORE INSERT OR UPDATE ON play_visit FOR EACH ROW EXECUTE FUNCTION keep_the_day_only();
COMMENT ON TABLE play_visit IS 'One row for each game page opened. Really deleted after 90 days, and not logged.';
COMMENT ON COLUMN play_visit.play_visit_id IS 'Random, made in the page''s memory and never stored on the device.';
COMMENT ON COLUMN play_visit.game_id IS 'The game.';
COMMENT ON COLUMN play_visit.build IS 'A short hash of the game''s page.';
COMMENT ON COLUMN play_visit.audience IS 'visitor, player (13 or over) or child.';
COMMENT ON COLUMN play_visit.account_id IS 'Personal, indirect. A player''s only, so that people coming back can be counted. Never a child''s.';
COMMENT ON COLUMN play_visit.visited_on IS 'The day, in the UK.';
COMMENT ON COLUMN play_visit.active_seconds IS 'Time played. Only rises.';
COMMENT ON COLUMN play_visit.ready_milliseconds IS 'How long until the game was ready, or null if it never was.';
COMMENT ON COLUMN play_visit.had_error IS 'Whether anything broke.';
COMMENT ON COLUMN play_visit.created_at IS 'The start of the day it was made. Never the time.';
COMMENT ON COLUMN play_visit.updated_at IS 'The start of the day it last changed. Never the time.';
COMMENT ON COLUMN play_visit.deleted_at IS 'Not used: rows are really deleted.';

-- Deleting an account takes its name off its visits at once.
CREATE FUNCTION unlink_play_visits() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
  UPDATE play_visit SET account_id = NULL WHERE account_id = NEW.account_id;
  RETURN NEW;
END $$;
CREATE TRIGGER account_unlink_play_visits AFTER UPDATE OF deleted_at ON account
  FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION unlink_play_visits();

CREATE TABLE game_usage (
  game_usage_id        uuid CONSTRAINT game_usage_pk PRIMARY KEY DEFAULT uuidv7(),
  game_id              uuid NOT NULL CONSTRAINT game_usage_game_fk REFERENCES game (game_id),
  period               text NOT NULL CONSTRAINT game_usage_period_ck CHECK (period IN ('day', 'week', 'month')),
  period_start         date NOT NULL,
  audience             text NOT NULL CONSTRAINT game_usage_audience_ck CHECK (audience IN ('all', 'visitor', 'player', 'child')),
  visit_count          integer NOT NULL,
  player_count         integer,
  returning_count      integer,
  total_seconds        bigint,
  median_seconds       integer,
  median_ready_milliseconds integer,
  p95_ready_milliseconds    integer,
  error_visit_count    integer,
  rooms_started_count  integer NOT NULL DEFAULT 0,
  rooms_finished_count integer NOT NULL DEFAULT 0,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  deleted_at           timestamptz,
  CONSTRAINT game_usage_uq UNIQUE (period, period_start, game_id, audience)
);
CREATE INDEX game_usage_game_ix ON game_usage (game_id);
CREATE TRIGGER game_usage_touch BEFORE UPDATE ON game_usage FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
COMMENT ON TABLE game_usage IS 'Totals for each game by day, week and month, kept for good. Nothing personal. Worked out again from the visits, so not logged.';
COMMENT ON COLUMN game_usage.game_usage_id IS 'The row.';
COMMENT ON COLUMN game_usage.game_id IS 'The game.';
COMMENT ON COLUMN game_usage.period IS 'day, week or month.';
COMMENT ON COLUMN game_usage.period_start IS 'Its first day, in the UK. A week starts on Monday.';
COMMENT ON COLUMN game_usage.audience IS 'all, visitor, player or child. The split is kept only when no part of it is small.';
COMMENT ON COLUMN game_usage.visit_count IS 'Visits.';
COMMENT ON COLUMN game_usage.player_count IS 'Different accounts, players only. Null: from 1 to 4, so not said.';
COMMENT ON COLUMN game_usage.returning_count IS 'Players also seen in the period before. Null: from 1 to 4.';
COMMENT ON COLUMN game_usage.total_seconds IS 'Time played. Null when there were too few visits to say.';
COMMENT ON COLUMN game_usage.median_seconds IS 'Median time played in a visit. Null when too few.';
COMMENT ON COLUMN game_usage.median_ready_milliseconds IS 'Median time until ready. Null when too few.';
COMMENT ON COLUMN game_usage.p95_ready_milliseconds IS '95th percentile of the same. Null when too few.';
COMMENT ON COLUMN game_usage.error_visit_count IS 'Visits where something broke. Null when too few.';
COMMENT ON COLUMN game_usage.rooms_started_count IS 'Multiplayer rooms. Nought until there are any.';
COMMENT ON COLUMN game_usage.rooms_finished_count IS 'Rooms that reached a finished game.';
COMMENT ON COLUMN game_usage.created_at IS 'When it was last worked out.';
COMMENT ON COLUMN game_usage.updated_at IS 'When it last changed.';
COMMENT ON COLUMN game_usage.deleted_at IS 'Not used.';

CREATE TABLE client_error (
  client_error_id  uuid CONSTRAINT client_error_pk PRIMARY KEY DEFAULT uuidv7(),
  fingerprint      text NOT NULL CONSTRAINT client_error_fingerprint_uq UNIQUE,
  game_id          uuid CONSTRAINT client_error_game_fk REFERENCES game (game_id),
  message          text NOT NULL CONSTRAINT client_error_message_ck CHECK (char_length(message) <= 300),
  position         text NOT NULL CONSTRAINT client_error_position_ck CHECK (char_length(position) <= 200),
  browser_family   text NOT NULL CONSTRAINT client_error_browser_ck CHECK (char_length(browser_family) <= 20),
  build            text NOT NULL CONSTRAINT client_error_build_ck CHECK (char_length(build) <= 40),
  occurrence_count bigint NOT NULL DEFAULT 1,
  first_seen_at    timestamptz NOT NULL,
  last_seen_at     timestamptz NOT NULL,
  resolved_at      timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz
);
CREATE INDEX client_error_last_seen_ix ON client_error (last_seen_at);
CREATE INDEX client_error_game_ix ON client_error (game_id);
CREATE TRIGGER client_error_day_only BEFORE INSERT OR UPDATE ON client_error FOR EACH ROW EXECUTE FUNCTION keep_the_day_only();
COMMENT ON TABLE client_error IS 'One row for each different fault, in a browser or the server. Really deleted 90 days after it was last seen, and not logged.';
COMMENT ON COLUMN client_error.client_error_id IS 'The fault.';
COMMENT ON COLUMN client_error.fingerprint IS 'A hash of the game, message and position, which makes one fault one row.';
COMMENT ON COLUMN client_error.game_id IS 'The game, or null for the server.';
COMMENT ON COLUMN client_error.message IS 'Cut short, with quoted words, numbers and addresses taken out.';
COMMENT ON COLUMN client_error.position IS 'File, line and column.';
COMMENT ON COLUMN client_error.browser_family IS 'Such as Chrome, or server. The latest to meet it.';
COMMENT ON COLUMN client_error.build IS 'The latest build to meet it.';
COMMENT ON COLUMN client_error.occurrence_count IS 'How many times.';
COMMENT ON COLUMN client_error.first_seen_at IS 'The start of the day it was first seen.';
COMMENT ON COLUMN client_error.last_seen_at IS 'The start of the day it was last seen.';
COMMENT ON COLUMN client_error.resolved_at IS 'When it was marked fixed. Nothing does that yet.';
COMMENT ON COLUMN client_error.created_at IS 'The start of the day it was made.';
COMMENT ON COLUMN client_error.updated_at IS 'The start of the day it last changed.';
COMMENT ON COLUMN client_error.deleted_at IS 'Not used: rows are really deleted.';
