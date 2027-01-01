-- Asking a friend to play (specs/friends.md, docs/data-design.md). Like a room and its seats, an
-- invitation isn't logged: it lasts two minutes, and goes with its room.

CREATE TABLE room_invitation (
  room_invitation_id  uuid CONSTRAINT room_invitation_pk PRIMARY KEY DEFAULT uuidv7(),
  multiplayer_room_id uuid NOT NULL CONSTRAINT room_invitation_room_fk REFERENCES multiplayer_room (multiplayer_room_id) ON DELETE CASCADE,
  account_id          uuid CONSTRAINT room_invitation_account_fk REFERENCES account (account_id),
  expires_at          timestamptz NOT NULL,
  answered_at         timestamptz,
  answer              text CONSTRAINT room_invitation_answer_ck CHECK (answer IN ('joined', 'not_now')),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT room_invitation_answered_ck CHECK ((answered_at IS NULL) = (answer IS NULL))
);
CREATE UNIQUE INDEX room_invitation_unanswered_uq ON room_invitation (multiplayer_room_id, account_id) WHERE answered_at IS NULL;
CREATE INDEX room_invitation_account_ix ON room_invitation (account_id);
COMMENT ON TABLE room_invitation IS 'A friend asked to play in a room. Goes with its room, and is not logged.';
COMMENT ON COLUMN room_invitation.room_invitation_id IS 'The invitation.';
COMMENT ON COLUMN room_invitation.multiplayer_room_id IS 'The room they are asked to.';
COMMENT ON COLUMN room_invitation.account_id IS 'Personal, indirect. Who is asked. Null once they delete their account.';
COMMENT ON COLUMN room_invitation.expires_at IS 'When it can no longer be answered, two minutes after it was made.';
COMMENT ON COLUMN room_invitation.answered_at IS 'When they answered, or null.';
COMMENT ON COLUMN room_invitation.answer IS 'joined or not_now, or null.';
COMMENT ON COLUMN room_invitation.created_at IS 'When they were asked.';
COMMENT ON COLUMN room_invitation.updated_at IS 'When it last changed.';
CREATE TRIGGER room_invitation_updated_at BEFORE UPDATE ON room_invitation FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

ALTER TABLE account ADD COLUMN invitations_paused boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN account.invitations_paused IS 'Their own switch: friends can''t ask them to play.';
CALL shadow_column('account', 'invitations_paused');

ALTER TABLE guardianship ADD COLUMN invitations_paused boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN guardianship.invitations_paused IS 'This adult''s switch for the child: friends can''t ask the child to play. The child can''t change it.';
CALL shadow_column('guardianship', 'invitations_paused');

-- The success signal, with nothing about who.
ALTER TABLE event_count DROP CONSTRAINT event_count_name_ck;
ALTER TABLE event_count ADD CONSTRAINT event_count_name_ck CHECK (event_name IN ('rooms_reconnected', 'friends_made_link', 'friends_made_game',
  'invitations_sent', 'invitations_joined', 'rooms_by_invitation'));
