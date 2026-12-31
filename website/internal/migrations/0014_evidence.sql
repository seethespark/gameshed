-- What a serious report needs, and keeping a banned person out (specs/evidence.md, docs/data-design.md).

CREATE TABLE evidence_hold (
  evidence_hold_id    uuid CONSTRAINT evidence_hold_pk PRIMARY KEY,
  -- No foreign key: the concern goes after two years, and the copy stands on its own.
  concern_id          uuid NOT NULL,
  taken_by_account_id uuid NOT NULL CONSTRAINT evidence_hold_taken_by_fk REFERENCES account (account_id),
  taken_at            timestamptz NOT NULL,
  expires_at          timestamptz NOT NULL,
  reference_number    text CONSTRAINT evidence_hold_reference_ck CHECK (reference_number ~ '^[A-Za-z0-9-]{1,40}$'),
  copy_encrypted      bytea NOT NULL,
  last_action         text NOT NULL CONSTRAINT evidence_hold_action_ck CHECK (last_action IN ('taken', 'opened', 'referenced', 'extended')),
  extension_reason    text CONSTRAINT evidence_hold_reason_ck CHECK (extension_reason IN ('police_asked', 'investigation_open', 'report_sent_later')),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  deleted_at          timestamptz,
  CONSTRAINT evidence_hold_life_ck CHECK (expires_at > taken_at)
);
CREATE INDEX evidence_hold_taken_by_ix ON evidence_hold (taken_by_account_id);
CREATE INDEX evidence_hold_expires_at_ix ON evidence_hold (expires_at);
COMMENT ON TABLE evidence_hold IS 'A separate, encrypted copy of what a serious report needs. Really deleted when its year ends, or sooner by an administrator. Logged only for who did what, and when.';
COMMENT ON COLUMN evidence_hold.evidence_hold_id IS 'The hold. The copy is encrypted to it, so it can''t be moved to another row.';
COMMENT ON COLUMN evidence_hold.concern_id IS 'The concern it was taken for. The concern may since have gone.';
COMMENT ON COLUMN evidence_hold.taken_by_account_id IS 'The administrator who took it.';
COMMENT ON COLUMN evidence_hold.taken_at IS 'When.';
COMMENT ON COLUMN evidence_hold.expires_at IS 'When it is to be deleted: a year after it was taken, or later if extended.';
COMMENT ON COLUMN evidence_hold.reference_number IS 'An outside body''s number for the report, such as the police''s. Not logged.';
COMMENT ON COLUMN evidence_hold.copy_encrypted IS 'Personal and sensitive. The copy, encrypted with the encryption key. Not logged.';
COMMENT ON COLUMN evidence_hold.last_action IS 'What was done last, so that the log says who took, opened, numbered and extended it.';
COMMENT ON COLUMN evidence_hold.extension_reason IS 'Why it was last extended, from a fixed list, or null.';
COMMENT ON COLUMN evidence_hold.created_at IS 'When the row was added.';
COMMENT ON COLUMN evidence_hold.updated_at IS 'When it last changed.';
COMMENT ON COLUMN evidence_hold.deleted_at IS 'Not used: rows are really deleted.';
CALL exclude_from_log('evidence_hold', 'copy_encrypted', 'personal data, kept in one place only');
CALL exclude_from_log('evidence_hold', 'reference_number', 'typed by a person');
CALL shadow('evidence_hold');

CREATE TABLE kept_out_identity (
  identity_hash bytea CONSTRAINT kept_out_identity_pk PRIMARY KEY CONSTRAINT kept_out_identity_hash_ck CHECK (length(identity_hash) = 32),
  address_hash  bytea NOT NULL CONSTRAINT kept_out_identity_address_ck CHECK (length(address_hash) = 32),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz
);
CREATE INDEX kept_out_identity_address_ix ON kept_out_identity (address_hash);
CREATE TRIGGER kept_out_identity_day_only BEFORE INSERT OR UPDATE ON kept_out_identity FOR EACH ROW EXECUTE FUNCTION keep_the_day_only();
COMMENT ON TABLE kept_out_identity IS 'Addresses and Google accounts that may not be used here, as keyed hashes. Nothing says whose. Kept until an administrator lifts them.';
COMMENT ON COLUMN kept_out_identity.identity_hash IS 'HMAC-SHA-256 of a sign-in address or a Google subject, under a key for this alone. Personal, indirect. Not logged.';
COMMENT ON COLUMN kept_out_identity.address_hash IS 'The hash of the address it was kept with, so that lifting by address lifts both. Not logged.';
COMMENT ON COLUMN kept_out_identity.created_at IS 'The start of the day it was made. Never the time.';
COMMENT ON COLUMN kept_out_identity.updated_at IS 'The start of the day it last changed.';
COMMENT ON COLUMN kept_out_identity.deleted_at IS 'Not used: rows are really deleted.';
CALL exclude_from_log('kept_out_identity', 'identity_hash', 'it stands for a person');
CALL exclude_from_log('kept_out_identity', 'address_hash', 'it stands for a person');
CALL shadow('kept_out_identity');
