-- Games, and the gates that open them and their features (docs/data-design.md, spec.md §6).

CREATE TABLE game (
  game_id     uuid CONSTRAINT game_pk PRIMARY KEY DEFAULT uuidv7(),
  folder      text NOT NULL CONSTRAINT game_folder_uq UNIQUE CONSTRAINT game_folder_ck CHECK (folder ~ '^[a-z0-9][a-z0-9_-]{0,39}$'),
  title       text NOT NULL CONSTRAINT game_title_ck CHECK (char_length(title) BETWEEN 1 AND 100),
  released_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  deleted_at  timestamptz
);
COMMENT ON TABLE game IS 'One row for each game folder, added by the server when it first sees it.';
COMMENT ON COLUMN game.game_id IS 'The game.';
COMMENT ON COLUMN game.folder IS 'Its folder, which is its address. Survives a new title.';
COMMENT ON COLUMN game.title IS 'What its page calls it.';
COMMENT ON COLUMN game.released_at IS 'When its gate was first opened, or null. Decides what counts as new.';
COMMENT ON COLUMN game.created_at IS 'When the server first saw it.';
COMMENT ON COLUMN game.updated_at IS 'When it last changed.';
COMMENT ON COLUMN game.deleted_at IS 'Not used: a game that has gone keeps its row, and its history.';
CALL shadow('game');

CREATE TABLE gate (
  gate_id         uuid CONSTRAINT gate_pk PRIMARY KEY DEFAULT uuidv7(),
  gate_key        text NOT NULL CONSTRAINT gate_key_uq UNIQUE CONSTRAINT gate_key_ck CHECK (gate_key ~ '^(game|feature)\.[a-z0-9][a-z0-9_-]{0,39}$'),
  is_open         boolean NOT NULL DEFAULT false,
  minimum_tier_id uuid CONSTRAINT gate_minimum_tier_fk REFERENCES tier (tier_id),
  is_stopped      boolean NOT NULL DEFAULT false,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  deleted_at      timestamptz
);
CREATE INDEX gate_minimum_tier_ix ON gate (minimum_tier_id);
COMMENT ON TABLE gate IS 'Whether each game and feature is open, and to whom.';
COMMENT ON COLUMN gate.gate_id IS 'The gate.';
COMMENT ON COLUMN gate.gate_key IS 'game.<folder> or feature.<name>.';
COMMENT ON COLUMN gate.is_open IS 'False: closed to all but named accounts and groups. A new one starts closed unless its game.json says released.';
COMMENT ON COLUMN gate.minimum_tier_id IS 'The lowest tier it is open to. Null: everybody, visitors included.';
COMMENT ON COLUMN gate.is_stopped IS 'Closed to everybody, whatever else is set. For when something is badly wrong.';
COMMENT ON COLUMN gate.created_at IS 'When it was added.';
COMMENT ON COLUMN gate.updated_at IS 'When it last changed.';
COMMENT ON COLUMN gate.deleted_at IS 'Not used.';
CALL shadow('gate');

CREATE TABLE gate_account_exception (
  gate_id    uuid NOT NULL CONSTRAINT gate_account_exception_gate_fk REFERENCES gate (gate_id),
  account_id uuid NOT NULL CONSTRAINT gate_account_exception_account_fk REFERENCES account (account_id),
  is_allowed boolean NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT gate_account_exception_pk PRIMARY KEY (gate_id, account_id)
);
CREATE INDEX gate_account_exception_account_ix ON gate_account_exception (account_id);
COMMENT ON TABLE gate_account_exception IS 'One account allowed through a gate, or kept out, by name. A link: rows are really deleted, and the log keeps them.';
COMMENT ON COLUMN gate_account_exception.gate_id IS 'The gate.';
COMMENT ON COLUMN gate_account_exception.account_id IS 'The account.';
COMMENT ON COLUMN gate_account_exception.is_allowed IS 'True lets them in. False keeps them out.';
COMMENT ON COLUMN gate_account_exception.created_at IS 'When it was added.';
COMMENT ON COLUMN gate_account_exception.updated_at IS 'When it last changed.';
CALL shadow('gate_account_exception');

CREATE TABLE gate_group_grant (
  gate_id         uuid NOT NULL CONSTRAINT gate_group_grant_gate_fk REFERENCES gate (gate_id),
  player_group_id uuid NOT NULL CONSTRAINT gate_group_grant_group_fk REFERENCES player_group (player_group_id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT gate_group_grant_pk PRIMARY KEY (gate_id, player_group_id)
);
CREATE INDEX gate_group_grant_group_ix ON gate_group_grant (player_group_id);
COMMENT ON TABLE gate_group_grant IS 'A group let through a gate even while it is closed. A link: rows are really deleted, and the log keeps them.';
COMMENT ON COLUMN gate_group_grant.gate_id IS 'The gate.';
COMMENT ON COLUMN gate_group_grant.player_group_id IS 'The group.';
COMMENT ON COLUMN gate_group_grant.created_at IS 'When it was added.';
CALL shadow('gate_group_grant');

CREATE UNIQUE INDEX player_group_staff_name_uq ON player_group (lower(name)) WHERE kind = 'staff' AND deleted_at IS NULL;
