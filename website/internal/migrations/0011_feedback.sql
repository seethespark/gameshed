-- What players tell us (specs/feedback.md, docs/data-design.md). Neither is logged: a log would keep
-- the words after they were due to go. Who resolved a concern, and how, is on the row.

CREATE TABLE game_feedback (
  game_feedback_id uuid CONSTRAINT game_feedback_pk PRIMARY KEY,
  account_id       uuid CONSTRAINT game_feedback_account_fk REFERENCES account (account_id),
  is_child         boolean NOT NULL,
  game_id          uuid CONSTRAINT game_feedback_game_fk REFERENCES game (game_id),
  score            smallint CONSTRAINT game_feedback_score_ck CHECK (score BETWEEN 1 AND 5),
  comment          text CONSTRAINT game_feedback_comment_ck CHECK (char_length(comment) BETWEEN 1 AND 4000),
  page_path        text NOT NULL CONSTRAINT game_feedback_path_ck CHECK (char_length(page_path) <= 100),
  build            text NOT NULL CONSTRAINT game_feedback_build_ck CHECK (char_length(build) <= 40),
  given_at         timestamptz NOT NULL,
  scrubbed_at      timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  CONSTRAINT game_feedback_child_ck CHECK (NOT is_child OR comment IS NULL),
  CONSTRAINT game_feedback_said_ck CHECK (score IS NOT NULL OR comment IS NOT NULL OR scrubbed_at IS NOT NULL)
);
CREATE INDEX game_feedback_given_ix ON game_feedback (given_at);
CREATE INDEX game_feedback_game_ix ON game_feedback (game_id);
CREATE INDEX game_feedback_account_ix ON game_feedback (account_id);
CREATE TRIGGER game_feedback_touch BEFORE UPDATE ON game_feedback FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
COMMENT ON TABLE game_feedback IS 'A face, a comment or both. The comment goes after two years, or with the account. Not logged.';
COMMENT ON COLUMN game_feedback.game_feedback_id IS 'The feedback.';
COMMENT ON COLUMN game_feedback.account_id IS 'Who. Null once they delete their account.';
COMMENT ON COLUMN game_feedback.is_child IS 'Personal, indirect. Whether they were a child then. A child''s name is never shown with it.';
COMMENT ON COLUMN game_feedback.game_id IS 'The game, or null for the shed.';
COMMENT ON COLUMN game_feedback.score IS 'The face, 1 (worst) to 5, or null.';
COMMENT ON COLUMN game_feedback.comment IS 'Personal, direct: people type anything. Never a child''s.';
COMMENT ON COLUMN game_feedback.page_path IS 'The page it was said about.';
COMMENT ON COLUMN game_feedback.build IS 'Which build of the game.';
COMMENT ON COLUMN game_feedback.given_at IS 'When.';
COMMENT ON COLUMN game_feedback.scrubbed_at IS 'When the comment was removed, or null.';
COMMENT ON COLUMN game_feedback.created_at IS 'When it was added.';
COMMENT ON COLUMN game_feedback.updated_at IS 'When it last changed.';
COMMENT ON COLUMN game_feedback.deleted_at IS 'Never set.';

-- Deleting an account takes its name and its words off what it said.
CREATE FUNCTION scrub_feedback() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
  UPDATE game_feedback SET account_id = NULL, comment = NULL, scrubbed_at = now() WHERE account_id = NEW.account_id;
  RETURN NEW;
END $$;
CREATE TRIGGER account_scrub_feedback AFTER UPDATE OF deleted_at ON account
  FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION scrub_feedback();

CREATE TABLE concern (
  concern_id             uuid CONSTRAINT concern_pk PRIMARY KEY,
  raised_by_account_id   uuid CONSTRAINT concern_raised_by_fk REFERENCES account (account_id),
  raised_by_nickname     text NOT NULL,
  is_child               boolean NOT NULL,
  kind                   text NOT NULL CONSTRAINT concern_kind_ck CHECK (kind IN ('bad_name', 'unknown_person', 'something_else')),
  raised_at              timestamptz NOT NULL,
  multiplayer_room_id    uuid,
  game_id                uuid CONSTRAINT concern_game_fk REFERENCES game (game_id),
  room_made_at           timestamptz,
  parent_told_at         timestamptz,
  admin_told_at          timestamptz,
  resolved_at            timestamptz,
  resolved_by_account_id uuid CONSTRAINT concern_resolved_by_fk REFERENCES account (account_id),
  resolution_note        text CONSTRAINT concern_note_ck CHECK (char_length(resolution_note) BETWEEN 1 AND 1000),
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  deleted_at             timestamptz,
  CONSTRAINT concern_resolved_ck CHECK ((resolved_at IS NULL) = (resolution_note IS NULL))
);
CREATE INDEX concern_raised_by_ix ON concern (raised_by_account_id);
CREATE INDEX concern_resolved_ix ON concern (resolved_at);
CREATE INDEX concern_game_ix ON concern (game_id);
CREATE INDEX concern_resolved_by_ix ON concern (resolved_by_account_id);
CREATE TRIGGER concern_touch BEFORE UPDATE ON concern FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
COMMENT ON TABLE concern IS 'Somebody said something is wrong. Kept until two years after it is resolved, then really deleted. Not logged.';
COMMENT ON COLUMN concern.concern_id IS 'The concern.';
COMMENT ON COLUMN concern.raised_by_account_id IS 'Who said so.';
COMMENT ON COLUMN concern.raised_by_nickname IS 'Personal, indirect. What they were called then.';
COMMENT ON COLUMN concern.is_child IS 'Personal, indirect. Whether they were a child, whose parents are told.';
COMMENT ON COLUMN concern.kind IS 'The choice they made.';
COMMENT ON COLUMN concern.raised_at IS 'When.';
COMMENT ON COLUMN concern.multiplayer_room_id IS 'The room, or null. No key to it: the room goes long before this does.';
COMMENT ON COLUMN concern.game_id IS 'The room''s game, or null.';
COMMENT ON COLUMN concern.room_made_at IS 'When the room was made, or null.';
COMMENT ON COLUMN concern.parent_told_at IS 'When an email to a parent got away, or null.';
COMMENT ON COLUMN concern.admin_told_at IS 'When an email to an administrator got away, or null.';
COMMENT ON COLUMN concern.resolved_at IS 'When an administrator marked it dealt with, or null.';
COMMENT ON COLUMN concern.resolved_by_account_id IS 'Who did.';
COMMENT ON COLUMN concern.resolution_note IS 'Personal, direct. What was done, in the administrator''s words.';
COMMENT ON COLUMN concern.created_at IS 'When it was added.';
COMMENT ON COLUMN concern.updated_at IS 'When it last changed.';
COMMENT ON COLUMN concern.deleted_at IS 'Never set: it is really deleted.';

CREATE TABLE concern_player (
  concern_player_id uuid CONSTRAINT concern_player_pk PRIMARY KEY DEFAULT uuidv7(),
  concern_id        uuid NOT NULL CONSTRAINT concern_player_concern_fk REFERENCES concern (concern_id) ON DELETE CASCADE,
  position          smallint NOT NULL,
  account_id        uuid CONSTRAINT concern_player_account_fk REFERENCES account (account_id),
  nickname          text NOT NULL,
  seat              smallint,
  is_maker          boolean NOT NULL,
  asked_at          timestamptz NOT NULL,
  admitted_at       timestamptz,
  left_at           timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT concern_player_uq UNIQUE (concern_id, position)
);
CREATE INDEX concern_player_account_ix ON concern_player (account_id);
COMMENT ON TABLE concern_player IS 'Who was in the room when the concern was raised, as they were. Goes with its concern.';
COMMENT ON COLUMN concern_player.concern_player_id IS 'This line.';
COMMENT ON COLUMN concern_player.concern_id IS 'The concern.';
COMMENT ON COLUMN concern_player.position IS 'The order they asked to join in.';
COMMENT ON COLUMN concern_player.account_id IS 'Who, or null if they had already deleted their account.';
COMMENT ON COLUMN concern_player.nickname IS 'Personal, indirect. What they were called then.';
COMMENT ON COLUMN concern_player.seat IS 'Their seat, or null if never let in.';
COMMENT ON COLUMN concern_player.is_maker IS 'Whether they made the room.';
COMMENT ON COLUMN concern_player.asked_at IS 'When they asked to join.';
COMMENT ON COLUMN concern_player.admitted_at IS 'When they were let in, or null.';
COMMENT ON COLUMN concern_player.left_at IS 'When they had left, or null.';
COMMENT ON COLUMN concern_player.created_at IS 'When it was added.';
