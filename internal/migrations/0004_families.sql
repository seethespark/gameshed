-- Families, and who looks after whom (docs/data-design.md). Staff groups use the same tables.

CREATE TABLE guardianship (
  guardianship_id             uuid CONSTRAINT guardianship_pk PRIMARY KEY DEFAULT uuidv7(),
  guardian_account_id         uuid NOT NULL CONSTRAINT guardianship_guardian_fk REFERENCES account (account_id),
  child_account_id            uuid NOT NULL CONSTRAINT guardianship_child_fk REFERENCES account (account_id),
  responsibility_confirmed_at timestamptz NOT NULL,
  may_play_with_friends       boolean NOT NULL DEFAULT false,
  created_at                  timestamptz NOT NULL DEFAULT now(),
  updated_at                  timestamptz NOT NULL DEFAULT now(),
  deleted_at                  timestamptz,
  CONSTRAINT guardianship_not_self_ck CHECK (guardian_account_id <> child_account_id)
);
CREATE UNIQUE INDEX guardianship_pair_uq ON guardianship (child_account_id, guardian_account_id) WHERE deleted_at IS NULL;
CREATE INDEX guardianship_guardian_ix ON guardianship (guardian_account_id);
COMMENT ON TABLE guardianship IS 'Which adult looks after which child. An account with a live row as the child is a child''s.';
COMMENT ON COLUMN guardianship.guardianship_id IS 'The guardianship.';
COMMENT ON COLUMN guardianship.guardian_account_id IS 'The adult.';
COMMENT ON COLUMN guardianship.child_account_id IS 'The child.';
COMMENT ON COLUMN guardianship.responsibility_confirmed_at IS 'When the adult said they are 18 or over and hold parental responsibility.';
COMMENT ON COLUMN guardianship.may_play_with_friends IS 'This adult agrees to friends outside the family. Every guardian must.';
COMMENT ON COLUMN guardianship.created_at IS 'When it began.';
COMMENT ON COLUMN guardianship.updated_at IS 'When it last changed.';
COMMENT ON COLUMN guardianship.deleted_at IS 'When it ended.';
CALL shadow('guardianship');

CREATE TABLE player_group (
  player_group_id uuid CONSTRAINT player_group_pk PRIMARY KEY,
  kind            text NOT NULL CONSTRAINT player_group_kind_ck CHECK (kind IN ('family', 'staff')),
  name            text CONSTRAINT player_group_name_ck CHECK (char_length(name) BETWEEN 1 AND 60),
  tier_id         uuid CONSTRAINT player_group_tier_fk REFERENCES tier (tier_id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  deleted_at      timestamptz,
  CONSTRAINT player_group_named_ck CHECK ((kind = 'staff') = (name IS NOT NULL))
);
CREATE INDEX player_group_tier_ix ON player_group (tier_id);
COMMENT ON TABLE player_group IS 'A set of accounts: a family, or staff who try games before release.';
COMMENT ON COLUMN player_group.player_group_id IS 'The group.';
COMMENT ON COLUMN player_group.kind IS 'family or staff.';
COMMENT ON COLUMN player_group.name IS 'What administrators call a staff group. Null for a family: we don''t ask for its name.';
COMMENT ON COLUMN player_group.tier_id IS 'The tier it lifts its members to, or null.';
COMMENT ON COLUMN player_group.created_at IS 'When it was made.';
COMMENT ON COLUMN player_group.updated_at IS 'When it last changed.';
COMMENT ON COLUMN player_group.deleted_at IS 'When it ended.';
CALL shadow('player_group');

CREATE TABLE player_group_membership (
  player_group_membership_id uuid CONSTRAINT player_group_membership_pk PRIMARY KEY DEFAULT uuidv7(),
  player_group_id            uuid NOT NULL CONSTRAINT player_group_membership_group_fk REFERENCES player_group (player_group_id),
  account_id                 uuid NOT NULL CONSTRAINT player_group_membership_account_fk REFERENCES account (account_id),
  role                       text NOT NULL CONSTRAINT player_group_membership_role_ck CHECK (role IN ('owner', 'member')),
  created_at                 timestamptz NOT NULL DEFAULT now(),
  updated_at                 timestamptz NOT NULL DEFAULT now(),
  deleted_at                 timestamptz
);
CREATE UNIQUE INDEX player_group_membership_pair_uq ON player_group_membership (player_group_id, account_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX player_group_membership_owner_uq ON player_group_membership (player_group_id) WHERE role = 'owner' AND deleted_at IS NULL;
CREATE INDEX player_group_membership_account_ix ON player_group_membership (account_id);
COMMENT ON TABLE player_group_membership IS 'Who is in which group. An account belongs to at most one family.';
COMMENT ON COLUMN player_group_membership.player_group_membership_id IS 'The membership.';
COMMENT ON COLUMN player_group_membership.player_group_id IS 'The group.';
COMMENT ON COLUMN player_group_membership.account_id IS 'Who is in it.';
COMMENT ON COLUMN player_group_membership.role IS 'owner or member. A group has at most one owner.';
COMMENT ON COLUMN player_group_membership.created_at IS 'When they joined.';
COMMENT ON COLUMN player_group_membership.updated_at IS 'When it last changed.';
COMMENT ON COLUMN player_group_membership.deleted_at IS 'When they left.';
CALL shadow('player_group_membership');

CREATE TABLE player_group_invitation (
  player_group_invitation_id uuid CONSTRAINT player_group_invitation_pk PRIMARY KEY DEFAULT uuidv7(),
  player_group_id            uuid NOT NULL CONSTRAINT player_group_invitation_group_fk REFERENCES player_group (player_group_id),
  invited_by_account_id      uuid NOT NULL CONSTRAINT player_group_invitation_invited_by_fk REFERENCES account (account_id),
  token_hash                 bytea NOT NULL CONSTRAINT player_group_invitation_token_uq UNIQUE CONSTRAINT player_group_invitation_token_ck CHECK (length(token_hash) = 32),
  created_at                 timestamptz NOT NULL DEFAULT now(),
  expires_at                 timestamptz NOT NULL,
  accepted_by_account_id     uuid CONSTRAINT player_group_invitation_accepted_by_fk REFERENCES account (account_id)
);
CREATE INDEX player_group_invitation_group_ix ON player_group_invitation (player_group_id);
CREATE INDEX player_group_invitation_invited_by_ix ON player_group_invitation (invited_by_account_id);
CREATE INDEX player_group_invitation_accepted_by_ix ON player_group_invitation (accepted_by_account_id);
CREATE INDEX player_group_invitation_expires_at_ix ON player_group_invitation (expires_at);
COMMENT ON TABLE player_group_invitation IS 'Links that let another adult into a family. Each works once. Really deleted 7 days after they expire, and not logged.';
COMMENT ON COLUMN player_group_invitation.player_group_invitation_id IS 'The invitation.';
COMMENT ON COLUMN player_group_invitation.player_group_id IS 'The family.';
COMMENT ON COLUMN player_group_invitation.invited_by_account_id IS 'Who made the link.';
COMMENT ON COLUMN player_group_invitation.token_hash IS 'SHA-256 of the secret in the link.';
COMMENT ON COLUMN player_group_invitation.created_at IS 'When it was made.';
COMMENT ON COLUMN player_group_invitation.expires_at IS '7 days later.';
COMMENT ON COLUMN player_group_invitation.accepted_by_account_id IS 'Who used it, or null.';

-- The rules one row can't state. Each check first locks the account it is about, so two changes
-- made at the same moment can't both pass.

CREATE FUNCTION check_guardianship() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM 1 FROM account WHERE account_id IN (NEW.child_account_id, NEW.guardian_account_id) ORDER BY account_id FOR UPDATE;
  IF NEW.deleted_at IS NULL THEN
    IF (SELECT count(*) FROM guardianship WHERE child_account_id = NEW.child_account_id AND deleted_at IS NULL) > 2 THEN
      RAISE EXCEPTION 'a child has at most two guardians' USING ERRCODE = '23514', CONSTRAINT = 'guardianship_two_ck';
    END IF;
    IF EXISTS (SELECT 1 FROM guardianship WHERE deleted_at IS NULL
                AND (child_account_id = NEW.guardian_account_id OR guardian_account_id = NEW.child_account_id)) THEN
      RAISE EXCEPTION 'a child can''t be a guardian' USING ERRCODE = '23514', CONSTRAINT = 'guardianship_adult_ck';
    END IF;
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER guardianship_check AFTER INSERT OR UPDATE ON guardianship FOR EACH ROW EXECUTE FUNCTION check_guardianship();

-- Checked at the end of a transaction: a child's login can never be left with nobody looking after it.
CREATE FUNCTION check_child_is_looked_after() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  _child uuid;
BEGIN
  IF TG_TABLE_NAME = 'guardianship' THEN _child := NEW.child_account_id; ELSE _child := NEW.account_id; END IF;
  IF EXISTS (SELECT 1 FROM sign_in_method WHERE account_id = _child AND kind = 'child' AND deleted_at IS NULL)
     AND NOT EXISTS (SELECT 1 FROM guardianship WHERE child_account_id = _child AND deleted_at IS NULL) THEN
    RAISE EXCEPTION 'a child needs a guardian' USING ERRCODE = '23514', CONSTRAINT = 'guardianship_one_ck';
  END IF;
  RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER guardianship_looked_after_ck AFTER INSERT OR UPDATE ON guardianship
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_child_is_looked_after();
CREATE CONSTRAINT TRIGGER sign_in_method_looked_after_ck AFTER INSERT ON sign_in_method
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_child_is_looked_after();

CREATE FUNCTION check_one_family() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.deleted_at IS NULL THEN
    PERFORM 1 FROM account WHERE account_id = NEW.account_id FOR UPDATE;
    IF (SELECT count(*) FROM player_group_membership AS m JOIN player_group AS g USING (player_group_id)
         WHERE m.account_id = NEW.account_id AND m.deleted_at IS NULL AND g.kind = 'family') > 1 THEN
      RAISE EXCEPTION 'an account belongs to at most one family' USING ERRCODE = '23514', CONSTRAINT = 'player_group_membership_one_family_ck';
    END IF;
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER player_group_membership_check AFTER INSERT OR UPDATE ON player_group_membership FOR EACH ROW EXECUTE FUNCTION check_one_family();
