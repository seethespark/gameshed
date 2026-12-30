-- The read-only Insights API (standards.md §6, specs/insights.md, docs/data-design.md).

CREATE TABLE insights_token (
  insights_token_id  uuid CONSTRAINT insights_token_pk PRIMARY KEY,
  agent_name         text NOT NULL CONSTRAINT insights_token_agent_ck CHECK (agent_name ~ '^agent(\.[a-z0-9-]+){1,3}$' AND char_length(agent_name) <= 60),
  token_hash         bytea NOT NULL CONSTRAINT insights_token_hash_uq UNIQUE CONSTRAINT insights_token_hash_ck CHECK (length(token_hash) = 32),
  made_by_account_id uuid NOT NULL CONSTRAINT insights_token_made_by_fk REFERENCES account (account_id),
  made_at            timestamptz NOT NULL,
  expires_at         timestamptz NOT NULL,
  revoked_at         timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  CONSTRAINT insights_token_life_ck CHECK (expires_at > made_at AND expires_at <= made_at + interval '2160 hours')
);
CREATE UNIQUE INDEX insights_token_agent_uq ON insights_token (agent_name) WHERE revoked_at IS NULL;
CREATE INDEX insights_token_made_by_ix ON insights_token (made_by_account_id);
COMMENT ON TABLE insights_token IS 'Leave for one agent to read the Insights API. The token itself is shown once and never kept.';
COMMENT ON COLUMN insights_token.insights_token_id IS 'The token''s row, never the token.';
COMMENT ON COLUMN insights_token.agent_name IS 'Which agent, such as agent.claude.sonnet. Never a person''s name.';
COMMENT ON COLUMN insights_token.token_hash IS 'SHA-256 of the token. A secret: not logged.';
COMMENT ON COLUMN insights_token.made_by_account_id IS 'The administrator who made it.';
COMMENT ON COLUMN insights_token.made_at IS 'When.';
COMMENT ON COLUMN insights_token.expires_at IS 'When it stops working, at most 90 days after it was made.';
COMMENT ON COLUMN insights_token.revoked_at IS 'When it was taken back, or null. This is its logical delete.';
COMMENT ON COLUMN insights_token.created_at IS 'When the row was added.';
COMMENT ON COLUMN insights_token.updated_at IS 'When it last changed.';
COMMENT ON COLUMN insights_token.deleted_at IS 'Not used: revoked_at says it.';
CALL exclude_from_log('insights_token', 'token_hash', 'a secret');
CALL shadow('insights_token');

CREATE TABLE insights_call (
  insights_call_id  uuid CONSTRAINT insights_call_pk PRIMARY KEY DEFAULT uuidv7(),
  insights_token_id uuid CONSTRAINT insights_call_token_fk REFERENCES insights_token (insights_token_id),
  endpoint          text NOT NULL CONSTRAINT insights_call_endpoint_ck CHECK (endpoint IN ('feedback', 'errors', 'events', 'jobs', 'deploys', 'other')),
  status            smallint NOT NULL,
  called_at         timestamptz NOT NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz
);
CREATE INDEX insights_call_called_at_ix ON insights_call (called_at);
CREATE INDEX insights_call_token_ix ON insights_call (insights_token_id, called_at);
COMMENT ON TABLE insights_call IS 'Every call to the Insights API, without what was asked or answered. It is its own history, kept two years.';
COMMENT ON COLUMN insights_call.insights_call_id IS 'The call.';
COMMENT ON COLUMN insights_call.insights_token_id IS 'The token used, or null for one nobody made.';
COMMENT ON COLUMN insights_call.endpoint IS 'Which part was asked for.';
COMMENT ON COLUMN insights_call.status IS 'The HTTP status answered.';
COMMENT ON COLUMN insights_call.called_at IS 'When.';
COMMENT ON COLUMN insights_call.created_at IS 'When the row was added.';
COMMENT ON COLUMN insights_call.deleted_at IS 'Not used: rows are really deleted.';

CREATE TABLE deployment (
  deployment_id uuid CONSTRAINT deployment_pk PRIMARY KEY DEFAULT uuidv7(),
  build         text NOT NULL CONSTRAINT deployment_build_uq UNIQUE CONSTRAINT deployment_build_ck CHECK (build ~ '^[0-9a-f]{7,12}$'),
  committed_at  timestamptz,
  first_seen_at timestamptz NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz
);
COMMENT ON TABLE deployment IS 'Each build of the site that has run here. Nothing about anybody. Kept two years.';
COMMENT ON COLUMN deployment.deployment_id IS 'The row.';
COMMENT ON COLUMN deployment.build IS 'The start of the commit it was built from.';
COMMENT ON COLUMN deployment.committed_at IS 'When that commit was made, if the build knows.';
COMMENT ON COLUMN deployment.first_seen_at IS 'When a server running it first started, to the minute.';
COMMENT ON COLUMN deployment.created_at IS 'When the row was added.';
COMMENT ON COLUMN deployment.deleted_at IS 'Not used: rows are really deleted.';

CREATE TABLE event_count (
  event_count_id   uuid CONSTRAINT event_count_pk PRIMARY KEY DEFAULT uuidv7(),
  event_name       text NOT NULL CONSTRAINT event_count_name_ck CHECK (event_name IN ('rooms_reconnected')),
  counted_on       date NOT NULL,
  occurrence_count bigint NOT NULL DEFAULT 1,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  CONSTRAINT event_count_uq UNIQUE (event_name, counted_on)
);
-- Nothing finer than the day, or a count could be matched against somebody's session.
CREATE TRIGGER event_count_day_only BEFORE INSERT OR UPDATE ON event_count FOR EACH ROW EXECUTE FUNCTION keep_the_day_only();
COMMENT ON TABLE event_count IS 'How many times something happened on a day, for things that leave no other trace. No account, room or address. Kept two years.';
COMMENT ON COLUMN event_count.event_count_id IS 'The row.';
COMMENT ON COLUMN event_count.event_name IS 'What happened.';
COMMENT ON COLUMN event_count.counted_on IS 'The day, in the UK.';
COMMENT ON COLUMN event_count.occurrence_count IS 'How many times.';
COMMENT ON COLUMN event_count.created_at IS 'The start of the day it was made.';
COMMENT ON COLUMN event_count.updated_at IS 'The start of the day it last changed.';
COMMENT ON COLUMN event_count.deleted_at IS 'Not used: rows are really deleted.';
