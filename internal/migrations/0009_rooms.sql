-- Who may play with whom (docs/data-design.md). The games themselves live in the multiplayer service.
-- Neither table is logged: a room changes every few minutes while it is played, and all of it goes
-- 30 days after the room ends.

CREATE TABLE multiplayer_room (
  multiplayer_room_id   uuid CONSTRAINT multiplayer_room_pk PRIMARY KEY,
  room_code             text NOT NULL CONSTRAINT multiplayer_room_code_ck CHECK (room_code ~ '^[A-HJ-NP-Z2-9]{8}$'),
  game_id               uuid NOT NULL CONSTRAINT multiplayer_room_game_fk REFERENCES game (game_id),
  created_by_account_id uuid CONSTRAINT multiplayer_room_created_by_fk REFERENCES account (account_id),
  seats                 smallint NOT NULL CONSTRAINT multiplayer_room_seats_ck CHECK (seats BETWEEN 2 AND 8),
  expires_at            timestamptz NOT NULL,
  finished_at           timestamptz,
  ended_at              timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX multiplayer_room_code_uq ON multiplayer_room (room_code) WHERE ended_at IS NULL;
CREATE INDEX multiplayer_room_created_by_ix ON multiplayer_room (created_by_account_id);
CREATE INDEX multiplayer_room_game_ix ON multiplayer_room (game_id);
CREATE INDEX multiplayer_room_expires_at_ix ON multiplayer_room (expires_at);
COMMENT ON TABLE multiplayer_room IS 'A game somebody made for their friends to join. The game itself is never here. Really deleted 30 days after it ends, and not logged.';
COMMENT ON COLUMN multiplayer_room.multiplayer_room_id IS 'The room, as the multiplayer service knows it.';
COMMENT ON COLUMN multiplayer_room.room_code IS 'What is in the link a friend is sent. No use to anybody the maker doesn''t let in.';
COMMENT ON COLUMN multiplayer_room.game_id IS 'The game.';
COMMENT ON COLUMN multiplayer_room.created_by_account_id IS 'Who made it, and lets others in. Null once they delete their account.';
COMMENT ON COLUMN multiplayer_room.seats IS 'How many can play.';
COMMENT ON COLUMN multiplayer_room.expires_at IS 'When it ends if nobody comes back. Each ticket puts it off.';
COMMENT ON COLUMN multiplayer_room.finished_at IS 'When a game in it was first played to its end, or null.';
COMMENT ON COLUMN multiplayer_room.ended_at IS 'When everybody had left, or null.';
COMMENT ON COLUMN multiplayer_room.created_at IS 'When it was made.';
COMMENT ON COLUMN multiplayer_room.updated_at IS 'When it last changed.';
CREATE TRIGGER multiplayer_room_updated_at BEFORE UPDATE ON multiplayer_room FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

CREATE TABLE multiplayer_room_seat (
  multiplayer_room_seat_id uuid CONSTRAINT multiplayer_room_seat_pk PRIMARY KEY,
  multiplayer_room_id      uuid NOT NULL CONSTRAINT multiplayer_room_seat_room_fk REFERENCES multiplayer_room (multiplayer_room_id) ON DELETE CASCADE,
  account_id               uuid CONSTRAINT multiplayer_room_seat_account_fk REFERENCES account (account_id),
  seat                     smallint CONSTRAINT multiplayer_room_seat_seat_ck CHECK (seat BETWEEN 0 AND 7),
  asked_at                 timestamptz NOT NULL,
  admitted_at              timestamptz,
  refused_at               timestamptz,
  left_at                  timestamptz,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT multiplayer_room_seat_account_uq UNIQUE (multiplayer_room_id, account_id),
  CONSTRAINT multiplayer_room_seat_seat_uq UNIQUE (multiplayer_room_id, seat),
  CONSTRAINT multiplayer_room_seat_admitted_ck CHECK ((admitted_at IS NULL) = (seat IS NULL)),
  CONSTRAINT multiplayer_room_seat_decided_ck CHECK (admitted_at IS NULL OR refused_at IS NULL)
);
CREATE INDEX multiplayer_room_seat_account_ix ON multiplayer_room_seat (account_id);
COMMENT ON TABLE multiplayer_room_seat IS 'Who asked to join a room, and who was let in. Goes with its room, and is not logged.';
COMMENT ON COLUMN multiplayer_room_seat.multiplayer_room_seat_id IS 'Their place in the room. What others in it are told instead of the account.';
COMMENT ON COLUMN multiplayer_room_seat.multiplayer_room_id IS 'The room.';
COMMENT ON COLUMN multiplayer_room_seat.account_id IS 'Who. Null once they delete their account.';
COMMENT ON COLUMN multiplayer_room_seat.seat IS 'Their seat, once let in. The maker has 0. Never given to anybody else.';
COMMENT ON COLUMN multiplayer_room_seat.asked_at IS 'When they asked.';
COMMENT ON COLUMN multiplayer_room_seat.admitted_at IS 'When the maker let them in, or null. No ticket is given before.';
COMMENT ON COLUMN multiplayer_room_seat.refused_at IS 'When the maker turned them away, or null. They can''t ask again.';
COMMENT ON COLUMN multiplayer_room_seat.left_at IS 'When they gave up their seat, or stopped waiting, or null.';
COMMENT ON COLUMN multiplayer_room_seat.created_at IS 'When it was added.';
COMMENT ON COLUMN multiplayer_room_seat.updated_at IS 'When it last changed.';
CREATE TRIGGER multiplayer_room_seat_updated_at BEFORE UPDATE ON multiplayer_room_seat FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
