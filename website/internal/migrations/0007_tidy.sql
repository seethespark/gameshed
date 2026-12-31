-- Deleting old records on time (specs/deletion.md), and handing a child's login over at 13
-- (specs/families.md).

-- A young person who has taken their login over stays in the family, but looks after nobody.
ALTER TABLE player_group_membership
  DROP CONSTRAINT player_group_membership_role_ck,
  ADD CONSTRAINT player_group_membership_role_ck CHECK (role IN ('owner', 'member', 'grown'));
COMMENT ON COLUMN player_group_membership.role IS 'owner, member (the other adult, or a child) or grown (took their own login over, and looks after nobody). A group has at most one owner.';

CREATE TABLE deletion_warning (
  account_id uuid CONSTRAINT deletion_warning_pk PRIMARY KEY CONSTRAINT deletion_warning_account_fk REFERENCES account (account_id),
  sent_at    timestamptz NOT NULL
);
COMMENT ON TABLE deletion_warning IS 'Who has been warned that their unused account will be deleted. Really deleted when they come back or go, and not logged.';
COMMENT ON COLUMN deletion_warning.account_id IS 'The account. A child''s is warned through the adults in the family.';
COMMENT ON COLUMN deletion_warning.sent_at IS 'When. Nothing is deleted for being unused until 14 days after.';

CREATE TABLE login_handover (
  token_hash          bytea CONSTRAINT login_handover_pk PRIMARY KEY CONSTRAINT login_handover_token_hash_ck CHECK (length(token_hash) = 32),
  account_id          uuid NOT NULL CONSTRAINT login_handover_account_uq UNIQUE CONSTRAINT login_handover_account_fk REFERENCES account (account_id),
  asked_by_account_id uuid NOT NULL CONSTRAINT login_handover_asked_by_fk REFERENCES account (account_id),
  email               text NOT NULL CONSTRAINT login_handover_email_ck CHECK (email = lower(btrim(email)) AND length(email) BETWEEN 3 AND 320),
  created_at          timestamptz NOT NULL,
  expires_at          timestamptz NOT NULL
);
CREATE INDEX login_handover_asked_by_ix ON login_handover (asked_by_account_id);
CREATE INDEX login_handover_expires_at_ix ON login_handover (expires_at);
COMMENT ON TABLE login_handover IS 'A child''s login waiting to become the young person''s own. Never a way of signing in. Really deleted, and not logged.';
COMMENT ON COLUMN login_handover.token_hash IS 'SHA-256 of the secret in the link.';
COMMENT ON COLUMN login_handover.account_id IS 'The child''s account.';
COMMENT ON COLUMN login_handover.asked_by_account_id IS 'The adult who asked.';
COMMENT ON COLUMN login_handover.email IS 'Personal, direct. The address the parent gave. Nobody has shown it is theirs.';
COMMENT ON COLUMN login_handover.created_at IS 'When it was asked for.';
COMMENT ON COLUMN login_handover.expires_at IS 'When the link stops working, and the row goes: 7 days later.';

CREATE TABLE tidy_run (
  tidy_run_id uuid CONSTRAINT tidy_run_pk PRIMARY KEY,
  started_at  timestamptz NOT NULL,
  finished_at timestamptz,
  counts      jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX tidy_run_started_at_ix ON tidy_run (started_at);
COMMENT ON TABLE tidy_run IS 'Each run of the deleting of old records: how many of what. Nothing personal.';
COMMENT ON COLUMN tidy_run.tidy_run_id IS 'The run.';
COMMENT ON COLUMN tidy_run.started_at IS 'When it began.';
COMMENT ON COLUMN tidy_run.finished_at IS 'When it ended, or null if it was stopped part way.';
COMMENT ON COLUMN tidy_run.counts IS 'How many rows or accounts went, by name. Never whose.';

-- The site can't change the log. This is the second exception: it removes rows of one log that are
-- over two years old, and can do nothing else. The age is fixed here and measured by the database's
-- clock, so a caller can't choose it.
CREATE FUNCTION trim_log(_table text, _most integer) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path FROM CURRENT AS $$
DECLARE
  _log  text := current_schema() || '_log';
  _name text := _table || '_log';
  _gone bigint;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
                  WHERE n.nspname = _log AND c.relname = _name AND c.relkind IN ('r', 'p')) THEN
    RAISE EXCEPTION 'there is no log of %', _table USING ERRCODE = '42P01';
  END IF;
  EXECUTE pg_catalog.format('DELETE FROM %1$I.%2$I WHERE logged_at < pg_catalog.now() - interval ''2 years'' AND log_id IN
    (SELECT log_id FROM %1$I.%2$I WHERE logged_at < pg_catalog.now() - interval ''2 years'' LIMIT $1)', _log, _name) USING _most;
  GET DIAGNOSTICS _gone = ROW_COUNT;
  RETURN _gone;
END $$;
REVOKE EXECUTE ON FUNCTION trim_log(text, integer) FROM PUBLIC;
