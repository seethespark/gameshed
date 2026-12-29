-- Accounts, ways of signing in, sessions and email (docs/data-design.md).

CREATE TABLE tier (
  tier_id      uuid CONSTRAINT tier_pk PRIMARY KEY DEFAULT uuidv7(),
  name         text NOT NULL CONSTRAINT tier_name_uq UNIQUE CONSTRAINT tier_name_ck CHECK (name ~ '^[a-z][a-z_]{0,30}$'),
  position     smallint NOT NULL CONSTRAINT tier_position_uq UNIQUE CONSTRAINT tier_position_ck CHECK (position BETWEEN 1 AND 100),
  is_available boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz
);
COMMENT ON TABLE tier IS 'What an account may be on. Each includes everything in the ones below it.';
COMMENT ON COLUMN tier.tier_id IS 'The tier.';
COMMENT ON COLUMN tier.name IS 'Its fixed name in the code. The words people see are in the message catalogue.';
COMMENT ON COLUMN tier.position IS 'Its place on the ladder. Higher includes lower.';
COMMENT ON COLUMN tier.is_available IS 'False while nobody can be put on it.';
COMMENT ON COLUMN tier.created_at IS 'When it was added.';
COMMENT ON COLUMN tier.updated_at IS 'When it last changed.';
COMMENT ON COLUMN tier.deleted_at IS 'When it was retired (soft delete).';
CALL shadow('tier');
INSERT INTO tier (name, position, is_available) VALUES ('free', 1, true), ('family', 2, false);

CREATE TABLE account (
  account_id   uuid CONSTRAINT account_pk PRIMARY KEY,
  nickname     text NOT NULL CONSTRAINT account_nickname_ck CHECK (char_length(nickname) BETWEEN 1 AND 24),
  tier_id      uuid NOT NULL CONSTRAINT account_tier_fk REFERENCES tier (tier_id),
  is_active    boolean NOT NULL DEFAULT true,
  last_used_on date NOT NULL DEFAULT current_date,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz
);
CREATE INDEX account_last_used_on_ix ON account (last_used_on) WHERE deleted_at IS NULL;
COMMENT ON TABLE account IS 'A player.';
COMMENT ON COLUMN account.account_id IS 'The account.';
COMMENT ON COLUMN account.nickname IS 'The only name others see. Personal, indirect. Scrubbed on deletion, here and in the log.';
COMMENT ON COLUMN account.tier_id IS 'Their own tier. A group can lift it.';
COMMENT ON COLUMN account.is_active IS 'False means they can''t sign in.';
COMMENT ON COLUMN account.last_used_on IS 'The last day they visited while signed in. Set at most once a day.';
COMMENT ON COLUMN account.created_at IS 'When they joined.';
COMMENT ON COLUMN account.updated_at IS 'When the account last changed.';
COMMENT ON COLUMN account.deleted_at IS 'When it was deleted. The row stays, with nothing personal in it.';
CALL shadow('account');

CREATE TABLE sign_in_method (
  sign_in_method_id uuid CONSTRAINT sign_in_method_pk PRIMARY KEY,
  account_id        uuid NOT NULL CONSTRAINT sign_in_method_account_fk REFERENCES account (account_id),
  kind              text NOT NULL CONSTRAINT sign_in_method_kind_ck CHECK (kind IN ('password', 'google', 'child')),
  email             text CONSTRAINT sign_in_method_email_ck CHECK (email = lower(btrim(email)) AND length(email) BETWEEN 3 AND 320),
  email_verified_at timestamptz,
  username          text CONSTRAINT sign_in_method_username_ck CHECK (username ~ '^[a-z0-9-]{3,24}$'),
  google_subject    text CONSTRAINT sign_in_method_google_subject_ck CHECK (length(google_subject) BETWEEN 1 AND 255),
  secret_hash       text,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  CONSTRAINT sign_in_method_shape_ck CHECK (CASE
    WHEN deleted_at IS NOT NULL THEN num_nonnulls(email, email_verified_at, username, google_subject, secret_hash) = 0
    WHEN kind = 'password' THEN num_nonnulls(email, secret_hash) = 2 AND num_nonnulls(username, google_subject) = 0
    WHEN kind = 'google' THEN num_nonnulls(email, email_verified_at, google_subject) = 3 AND num_nonnulls(username, secret_hash) = 0
    ELSE num_nonnulls(username, secret_hash) = 2 AND num_nonnulls(email, email_verified_at, google_subject) = 0
  END)
);
CREATE UNIQUE INDEX sign_in_method_email_uq ON sign_in_method (email) WHERE kind = 'password' AND deleted_at IS NULL;
CREATE UNIQUE INDEX sign_in_method_username_uq ON sign_in_method (username) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX sign_in_method_google_subject_uq ON sign_in_method (google_subject) WHERE deleted_at IS NULL;
CREATE INDEX sign_in_method_account_ix ON sign_in_method (account_id);
COMMENT ON TABLE sign_in_method IS 'One way an account can prove who it is. An account can have several.';
COMMENT ON COLUMN sign_in_method.sign_in_method_id IS 'The method.';
COMMENT ON COLUMN sign_in_method.account_id IS 'Whose it is.';
COMMENT ON COLUMN sign_in_method.kind IS 'password, google or child.';
COMMENT ON COLUMN sign_in_method.email IS 'Personal, direct. Always null for a child. Kept out of the log.';
COMMENT ON COLUMN sign_in_method.email_verified_at IS 'When they showed the address is theirs, or null.';
COMMENT ON COLUMN sign_in_method.username IS 'A child''s username. Personal, indirect. Kept out of the log.';
COMMENT ON COLUMN sign_in_method.google_subject IS 'Google''s own identifier, which is matched rather than the email. Kept out of the log.';
COMMENT ON COLUMN sign_in_method.secret_hash IS 'Argon2id hash of the password or passphrase. Kept out of the log.';
COMMENT ON COLUMN sign_in_method.created_at IS 'When it was added.';
COMMENT ON COLUMN sign_in_method.updated_at IS 'When it last changed.';
COMMENT ON COLUMN sign_in_method.deleted_at IS 'When it was removed. Everything personal goes with it.';
CALL exclude_from_log('sign_in_method', 'email', 'personal, and not needed to explain a change');
CALL exclude_from_log('sign_in_method', 'username', 'personal, and not needed to explain a change');
CALL exclude_from_log('sign_in_method', 'google_subject', 'personal, and not needed to explain a change');
CALL exclude_from_log('sign_in_method', 'secret_hash', 'a secret');
CALL shadow('sign_in_method');

CREATE TABLE session (
  token_hash           bytea CONSTRAINT session_pk PRIMARY KEY CONSTRAINT session_token_hash_ck CHECK (length(token_hash) = 32),
  account_id           uuid NOT NULL CONSTRAINT session_account_fk REFERENCES account (account_id),
  created_at           timestamptz NOT NULL DEFAULT now(),
  last_seen_at         timestamptz NOT NULL DEFAULT now(),
  expires_at           timestamptz NOT NULL,
  passkey_confirmed_at timestamptz,
  CONSTRAINT session_expiry_ck CHECK (expires_at > created_at AND expires_at <= last_seen_at + interval '91 days')
);
CREATE INDEX session_account_ix ON session (account_id);
CREATE INDEX session_expires_at_ix ON session (expires_at);
COMMENT ON TABLE session IS 'Browsers that are signed in. Really deleted, and not logged.';
COMMENT ON COLUMN session.token_hash IS 'SHA-256 of the cookie. The cookie itself is never stored.';
COMMENT ON COLUMN session.account_id IS 'Who is signed in.';
COMMENT ON COLUMN session.created_at IS 'When they signed in.';
COMMENT ON COLUMN session.last_seen_at IS 'When it was last used, to the minute.';
COMMENT ON COLUMN session.expires_at IS '90 days after the last visit.';
COMMENT ON COLUMN session.passkey_confirmed_at IS 'When an administrator last used a passkey here, or null.';

CREATE TABLE sign_in_token (
  token_hash        bytea CONSTRAINT sign_in_token_pk PRIMARY KEY CONSTRAINT sign_in_token_hash_ck CHECK (length(token_hash) = 32),
  sign_in_method_id uuid NOT NULL CONSTRAINT sign_in_token_method_fk REFERENCES sign_in_method (sign_in_method_id),
  purpose           text NOT NULL CONSTRAINT sign_in_token_purpose_ck CHECK (purpose IN ('verify', 'reset')),
  created_at        timestamptz NOT NULL DEFAULT now(),
  expires_at        timestamptz NOT NULL,
  used_at           timestamptz
);
CREATE INDEX sign_in_token_method_ix ON sign_in_token (sign_in_method_id);
CREATE INDEX sign_in_token_expires_at_ix ON sign_in_token (expires_at);
COMMENT ON TABLE sign_in_token IS 'Links sent by email. Each works once. Really deleted 7 days after they expire, and not logged.';
COMMENT ON COLUMN sign_in_token.token_hash IS 'SHA-256 of the secret in the link.';
COMMENT ON COLUMN sign_in_token.sign_in_method_id IS 'What it was sent for.';
COMMENT ON COLUMN sign_in_token.purpose IS 'verify an address, or reset a password.';
COMMENT ON COLUMN sign_in_token.created_at IS 'When it was sent.';
COMMENT ON COLUMN sign_in_token.expires_at IS 'When it stops working: 48 hours to verify, 1 hour to reset.';
COMMENT ON COLUMN sign_in_token.used_at IS 'When it was used, or null.';

CREATE TABLE sign_in_event (
  sign_in_event_id uuid CONSTRAINT sign_in_event_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id       uuid CONSTRAINT sign_in_event_account_fk REFERENCES account (account_id),
  kind             text NOT NULL CONSTRAINT sign_in_event_kind_ck CHECK (kind ~ '^[a-z][a-z_]{1,40}$'),
  occurred_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sign_in_event_occurred_at_ix ON sign_in_event (occurred_at);
COMMENT ON TABLE sign_in_event IS 'A record of signing in, failing to, and changes to how. It is its own history, kept 90 days.';
COMMENT ON COLUMN sign_in_event.sign_in_event_id IS 'The event.';
COMMENT ON COLUMN sign_in_event.account_id IS 'Whose account, or null if there wasn''t one. The name that was tried is never kept.';
COMMENT ON COLUMN sign_in_event.kind IS 'What happened, such as signed_in or sign_in_failed.';
COMMENT ON COLUMN sign_in_event.occurred_at IS 'When.';

CREATE TABLE attempt_count (
  bucket         bytea CONSTRAINT attempt_count_pk PRIMARY KEY CONSTRAINT attempt_count_bucket_ck CHECK (length(bucket) = 32),
  attempts       integer NOT NULL CONSTRAINT attempt_count_attempts_ck CHECK (attempts > 0),
  window_ends_at timestamptz NOT NULL
);
CREATE INDEX attempt_count_window_ends_at_ix ON attempt_count (window_ends_at);
COMMENT ON TABLE attempt_count IS 'How often something was tried lately, to slow down guessing. Really deleted when the window ends, and not logged.';
COMMENT ON COLUMN attempt_count.bucket IS 'A keyed hash of what is being limited, such as an address. It can''t be turned back without the key.';
COMMENT ON COLUMN attempt_count.attempts IS 'Tries in this window.';
COMMENT ON COLUMN attempt_count.window_ends_at IS 'When counting starts again.';

CREATE TABLE email_sent (
  email_sent_id      uuid CONSTRAINT email_sent_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id         uuid CONSTRAINT email_sent_account_fk REFERENCES account (account_id),
  template           text NOT NULL CONSTRAINT email_sent_template_ck CHECK (template ~ '^[a-z][a-z_]{1,40}$'),
  provider_reference text,
  sent_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_sent_sent_at_ix ON email_sent (sent_at);
COMMENT ON TABLE email_sent IS 'Which emails were sent. Never the address or the words. Kept 90 days, and not logged.';
COMMENT ON COLUMN email_sent.email_sent_id IS 'The email.';
COMMENT ON COLUMN email_sent.account_id IS 'Whose account it was about.';
COMMENT ON COLUMN email_sent.template IS 'Which message it was.';
COMMENT ON COLUMN email_sent.provider_reference IS 'Postmark''s id for it, to trace a delivery problem.';
COMMENT ON COLUMN email_sent.sent_at IS 'When.';

-- The site can't change the log. This is the one exception: it removes a deleted player's old
-- nicknames from it. It refuses for an account that hasn't been deleted.
CREATE FUNCTION scrub_account_log(_account_id uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
DECLARE
  _deleted boolean;
BEGIN
  -- Schemas are spelled out, as a caller's temporary table called account would be found first.
  EXECUTE pg_catalog.format('SELECT deleted_at IS NOT NULL FROM %I.account WHERE account_id = $1', current_schema())
    INTO _deleted USING _account_id;
  IF _deleted IS NOT TRUE THEN
    RAISE EXCEPTION 'account % is not deleted', _account_id USING ERRCODE = '55000';
  END IF;
  EXECUTE pg_catalog.format('UPDATE %I.account_log SET nickname = ''-'' WHERE account_id = $1', current_schema() || '_log')
    USING _account_id;
END $$;
