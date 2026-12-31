-- Stars on the shelf (specs/shelf.md, docs/data-design.md).

CREATE TABLE game_vote (
  game_vote_id uuid CONSTRAINT game_vote_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id   uuid NOT NULL CONSTRAINT game_vote_account_fk REFERENCES account (account_id),
  game_id      uuid NOT NULL CONSTRAINT game_vote_game_fk REFERENCES game (game_id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  CONSTRAINT game_vote_uq UNIQUE (account_id, game_id)
);
CREATE INDEX game_vote_game_ix ON game_vote (game_id);
CREATE TRIGGER game_vote_touch BEFORE UPDATE ON game_vote FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
COMMENT ON TABLE game_vote IS 'One account''s star on one game. Taken back, or gone with the account, it is marked deleted.';
COMMENT ON COLUMN game_vote.game_vote_id IS 'The vote.';
COMMENT ON COLUMN game_vote.account_id IS 'Personal, indirect. Who starred it.';
COMMENT ON COLUMN game_vote.game_id IS 'The game.';
COMMENT ON COLUMN game_vote.created_at IS 'When they first starred it.';
COMMENT ON COLUMN game_vote.updated_at IS 'When the star was last given or taken back.';
COMMENT ON COLUMN game_vote.deleted_at IS 'When the star was taken back, or the account deleted. Null while it counts.';
CALL shadow('game_vote');

-- Deleting an account takes its stars with it.
CREATE FUNCTION delete_votes() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
  UPDATE game_vote SET deleted_at = now() WHERE account_id = NEW.account_id AND deleted_at IS NULL;
  RETURN NEW;
END $$;
CREATE TRIGGER account_delete_votes AFTER UPDATE OF deleted_at ON account
  FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION delete_votes();
