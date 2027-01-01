-- Who has agreed to be friends with whom (specs/friends.md, docs/data-design.md). Family aren't
-- here: they are read from the family.

CREATE TABLE friendship (
  friendship_id     uuid CONSTRAINT friendship_pk PRIMARY KEY DEFAULT uuidv7(),
  lower_account_id  uuid NOT NULL CONSTRAINT friendship_lower_fk REFERENCES account (account_id),
  higher_account_id uuid NOT NULL CONSTRAINT friendship_higher_fk REFERENCES account (account_id),
  became_by         text NOT NULL CONSTRAINT friendship_became_by_ck CHECK (became_by IN ('link', 'game')),
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  CONSTRAINT friendship_pair_ck CHECK (lower_account_id < higher_account_id)
);
CREATE UNIQUE INDEX friendship_pair_uq ON friendship (lower_account_id, higher_account_id) WHERE deleted_at IS NULL;
CREATE INDEX friendship_higher_ix ON friendship (higher_account_id);
COMMENT ON TABLE friendship IS 'Two accounts that have agreed to be friends. Marked deleted when either removes it, and really deleted 30 days later.';
COMMENT ON COLUMN friendship.friendship_id IS 'The friendship. What pages speak of, instead of the other''s account.';
COMMENT ON COLUMN friendship.lower_account_id IS 'Personal, indirect. The lesser of the two ids, so that a pair can''t be kept twice.';
COMMENT ON COLUMN friendship.higher_account_id IS 'Personal, indirect. The other.';
COMMENT ON COLUMN friendship.became_by IS 'How: a link, or being let into a game.';
COMMENT ON COLUMN friendship.created_at IS 'When they became friends.';
COMMENT ON COLUMN friendship.updated_at IS 'When it last changed.';
COMMENT ON COLUMN friendship.deleted_at IS 'When it ended, or null.';
CALL shadow('friendship');

CREATE TABLE friend_link (
  friend_link_id         uuid CONSTRAINT friend_link_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id             uuid NOT NULL CONSTRAINT friend_link_account_fk REFERENCES account (account_id),
  code_hash              bytea NOT NULL CONSTRAINT friend_link_code_uq UNIQUE CONSTRAINT friend_link_code_ck CHECK (length(code_hash) = 32),
  expires_at             timestamptz NOT NULL,
  answered_by_account_id uuid CONSTRAINT friend_link_answered_by_fk REFERENCES account (account_id),
  answered_at            timestamptz,
  decided_at             timestamptz,
  accepted               boolean,
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  deleted_at             timestamptz,
  CONSTRAINT friend_link_answered_ck CHECK ((answered_by_account_id IS NULL) = (answered_at IS NULL)),
  CONSTRAINT friend_link_decided_ck CHECK ((decided_at IS NULL) = (accepted IS NULL))
);
CREATE INDEX friend_link_account_ix ON friend_link (account_id);
CREATE INDEX friend_link_answered_by_ix ON friend_link (answered_by_account_id);
COMMENT ON TABLE friend_link IS 'A link somebody made for one person to become their friend. Really deleted 7 days after it ends.';
COMMENT ON COLUMN friend_link.friend_link_id IS 'The link.';
COMMENT ON COLUMN friend_link.account_id IS 'Personal, indirect. Who made it.';
COMMENT ON COLUMN friend_link.code_hash IS 'HMAC of the code in the link, under a key for this. A secret: not logged.';
COMMENT ON COLUMN friend_link.expires_at IS 'When it stops working, 7 days after it was made.';
COMMENT ON COLUMN friend_link.answered_by_account_id IS 'Personal, indirect. Who opened it and said yes, or null.';
COMMENT ON COLUMN friend_link.answered_at IS 'When they did.';
COMMENT ON COLUMN friend_link.decided_at IS 'When whoever made it said yes or no to them, or null.';
COMMENT ON COLUMN friend_link.accepted IS 'What they said.';
COMMENT ON COLUMN friend_link.created_at IS 'When it was made.';
COMMENT ON COLUMN friend_link.updated_at IS 'When it last changed.';
COMMENT ON COLUMN friend_link.deleted_at IS 'When it was cancelled, or an account in it deleted.';
CALL exclude_from_log('friend_link', 'code_hash', 'a secret');
CALL shadow('friend_link');

CREATE TABLE friend_refusal (
  friend_refusal_id  uuid CONSTRAINT friend_refusal_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id         uuid NOT NULL CONSTRAINT friend_refusal_account_fk REFERENCES account (account_id),
  refused_account_id uuid NOT NULL CONSTRAINT friend_refusal_refused_fk REFERENCES account (account_id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  CONSTRAINT friend_refusal_not_self_ck CHECK (account_id <> refused_account_id)
);
CREATE UNIQUE INDEX friend_refusal_pair_uq ON friend_refusal (account_id, refused_account_id) WHERE deleted_at IS NULL;
CREATE INDEX friend_refusal_refused_ix ON friend_refusal (refused_account_id);
COMMENT ON TABLE friend_refusal IS 'Somebody who isn''t to be asked by another, or has hidden a brother or sister. Kept until taken back or either account is deleted.';
COMMENT ON COLUMN friend_refusal.friend_refusal_id IS 'The refusal.';
COMMENT ON COLUMN friend_refusal.account_id IS 'Personal, indirect. Who doesn''t want to be asked.';
COMMENT ON COLUMN friend_refusal.refused_account_id IS 'Personal, indirect. By whom.';
COMMENT ON COLUMN friend_refusal.created_at IS 'When.';
COMMENT ON COLUMN friend_refusal.updated_at IS 'When it last changed.';
COMMENT ON COLUMN friend_refusal.deleted_at IS 'When it was taken back, or an account in it deleted.';
CALL shadow('friend_refusal');

-- Deleting an account ends everything it has here, on either side.
CREATE FUNCTION delete_friends() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
  UPDATE friendship SET deleted_at = now()
   WHERE (lower_account_id = NEW.account_id OR higher_account_id = NEW.account_id) AND deleted_at IS NULL;
  UPDATE friend_link SET deleted_at = now()
   WHERE (account_id = NEW.account_id OR answered_by_account_id = NEW.account_id) AND deleted_at IS NULL;
  UPDATE friend_refusal SET deleted_at = now()
   WHERE (account_id = NEW.account_id OR refused_account_id = NEW.account_id) AND deleted_at IS NULL;
  RETURN NEW;
END $$;
CREATE TRIGGER account_delete_friends AFTER UPDATE OF deleted_at ON account
  FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION delete_friends();

-- The success signal: friendships made each day, by link and by game, with nothing about who.
ALTER TABLE event_count DROP CONSTRAINT event_count_name_ck;
ALTER TABLE event_count ADD CONSTRAINT event_count_name_ck CHECK (event_name IN ('rooms_reconnected', 'friends_made_link', 'friends_made_game'));
