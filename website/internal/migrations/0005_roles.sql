-- Roles, and the passkeys that administrators must use (docs/data-design.md). Roles began as
-- plinth's rbac tables.

CREATE TABLE permission (
  permission_code text CONSTRAINT permission_pk PRIMARY KEY CONSTRAINT permission_code_ck CHECK (permission_code ~ '^[a-z]+\.[a-z_]+$'),
  is_retired      boolean NOT NULL DEFAULT false,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  deleted_at      timestamptz
);
COMMENT ON TABLE permission IS 'What an administrator may do. Declared in the code and copied here by gameshed-admin migrate.';
COMMENT ON COLUMN permission.permission_code IS 'The permission, such as accounts.manage.';
COMMENT ON COLUMN permission.is_retired IS 'The code no longer declares it. It allows nothing.';
COMMENT ON COLUMN permission.created_at IS 'When it was first declared.';
COMMENT ON COLUMN permission.updated_at IS 'When it last changed.';
COMMENT ON COLUMN permission.deleted_at IS 'Never set: retired is enough.';
CALL shadow('permission');

-- A built-in role keeps its name and can't be deleted. A CHECK would be got round by clearing
-- is_system first.
CREATE FUNCTION guard_role() RETURNS trigger LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND OLD.is_system AND (NEW.name <> OLD.name OR NOT NEW.is_system OR NEW.deleted_at IS NOT NULL) THEN
    RAISE EXCEPTION 'a built-in role is fixed' USING ERRCODE = '23514', CONSTRAINT = 'role_fixed_ck';
  END IF;
  RETURN NEW;
END $$;

CREATE TABLE role (
  role_id    uuid CONSTRAINT role_pk PRIMARY KEY,
  name       text NOT NULL CONSTRAINT role_name_ck CHECK (char_length(name) BETWEEN 1 AND 60 AND name = btrim(name)),
  is_system  boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE UNIQUE INDEX role_name_uq ON role (lower(name)) WHERE deleted_at IS NULL;
COMMENT ON TABLE role IS 'A named set of permissions.';
COMMENT ON COLUMN role.role_id IS 'The role.';
COMMENT ON COLUMN role.name IS 'What it is called. Unique, whatever the capitals.';
COMMENT ON COLUMN role.is_system IS 'Built in: it keeps its name and can''t be deleted.';
COMMENT ON COLUMN role.created_at IS 'When it was made.';
COMMENT ON COLUMN role.updated_at IS 'When it last changed.';
COMMENT ON COLUMN role.deleted_at IS 'When it was deleted (soft delete).';
CALL shadow('role', false, 'guard_role');

CREATE TABLE role_permission (
  role_id         uuid NOT NULL CONSTRAINT role_permission_role_fk REFERENCES role (role_id),
  permission_code text NOT NULL CONSTRAINT role_permission_permission_fk REFERENCES permission (permission_code),
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT role_permission_pk PRIMARY KEY (role_id, permission_code)
);
CREATE INDEX role_permission_permission_ix ON role_permission (permission_code);
COMMENT ON TABLE role_permission IS 'What each role may do. A link: rows are really deleted, and the log keeps them.';
COMMENT ON COLUMN role_permission.role_id IS 'The role.';
COMMENT ON COLUMN role_permission.permission_code IS 'The permission.';
COMMENT ON COLUMN role_permission.created_at IS 'When the role was given it.';
CALL shadow('role_permission');

CREATE TABLE account_role (
  account_id uuid NOT NULL CONSTRAINT account_role_account_fk REFERENCES account (account_id),
  role_id    uuid NOT NULL CONSTRAINT account_role_role_fk REFERENCES role (role_id),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT account_role_pk PRIMARY KEY (account_id, role_id)
);
CREATE INDEX account_role_role_ix ON account_role (role_id);
COMMENT ON TABLE account_role IS 'Who holds which role. A link: rows are really deleted, and the log keeps them and who did it.';
COMMENT ON COLUMN account_role.account_id IS 'The account.';
COMMENT ON COLUMN account_role.role_id IS 'The role.';
COMMENT ON COLUMN account_role.created_at IS 'When it was given.';
CALL shadow('account_role');

-- Somebody must always be able to give out roles. Checked at the end of a transaction, after any
-- change that could have removed the last of them. Locking the permission's row makes two changes at
-- the same moment take turns. It says nothing until somebody holds the permission.
CREATE FUNCTION check_role_holder() RETURNS trigger LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
  _relevant boolean;
BEGIN
  IF TG_TABLE_NAME = 'account_role' THEN
    _relevant := EXISTS (SELECT 1 FROM role_permission WHERE role_id = OLD.role_id AND permission_code = 'roles.assign');
  ELSIF TG_TABLE_NAME = 'role_permission' THEN
    _relevant := OLD.permission_code = 'roles.assign' AND EXISTS (SELECT 1 FROM account_role WHERE role_id = OLD.role_id);
  ELSIF TG_TABLE_NAME = 'role' THEN
    _relevant := EXISTS (SELECT 1 FROM role_permission WHERE role_id = OLD.role_id AND permission_code = 'roles.assign')
             AND EXISTS (SELECT 1 FROM account_role WHERE role_id = OLD.role_id);
  ELSE
    _relevant := EXISTS (SELECT 1 FROM account_role JOIN role_permission USING (role_id)
                          WHERE account_id = OLD.account_id AND permission_code = 'roles.assign');
  END IF;
  IF _relevant THEN
    PERFORM 1 FROM permission WHERE permission_code = 'roles.assign' FOR NO KEY UPDATE;
    IF NOT EXISTS (SELECT 1 FROM account_role AS h JOIN role AS r USING (role_id) JOIN role_permission AS p USING (role_id) JOIN account AS a USING (account_id)
                    WHERE p.permission_code = 'roles.assign' AND r.deleted_at IS NULL AND a.is_active AND a.deleted_at IS NULL) THEN
      RAISE EXCEPTION 'somebody must be able to give out roles' USING ERRCODE = '23514', CONSTRAINT = 'role_last_holder_ck';
    END IF;
  END IF;
  RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER account_role_last_holder_ck AFTER DELETE ON account_role
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_role_holder();
CREATE CONSTRAINT TRIGGER role_permission_last_holder_ck AFTER DELETE ON role_permission
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_role_holder();
CREATE CONSTRAINT TRIGGER role_last_holder_ck AFTER UPDATE OF deleted_at ON role
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_role_holder();
CREATE CONSTRAINT TRIGGER account_last_holder_ck AFTER UPDATE OF is_active, deleted_at ON account
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_role_holder();

CREATE TABLE passkey (
  passkey_id         uuid CONSTRAINT passkey_pk PRIMARY KEY,
  account_id         uuid NOT NULL CONSTRAINT passkey_account_fk REFERENCES account (account_id),
  label              text NOT NULL CONSTRAINT passkey_label_ck CHECK (char_length(label) BETWEEN 1 AND 60),
  credential_id      bytea,
  public_key         bytea,
  sign_count         bigint NOT NULL DEFAULT 0 CONSTRAINT passkey_sign_count_ck CHECK (sign_count >= 0),
  is_backup_eligible boolean NOT NULL DEFAULT false,
  is_backed_up       boolean NOT NULL DEFAULT false,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  CONSTRAINT passkey_shape_ck CHECK (num_nonnulls(credential_id, public_key) = CASE WHEN deleted_at IS NULL THEN 2 ELSE 0 END)
);
CREATE UNIQUE INDEX passkey_credential_uq ON passkey (credential_id) WHERE deleted_at IS NULL;
CREATE INDEX passkey_account_ix ON passkey (account_id);
COMMENT ON TABLE passkey IS 'Passkeys administrators use before any admin page opens.';
COMMENT ON COLUMN passkey.passkey_id IS 'The passkey.';
COMMENT ON COLUMN passkey.account_id IS 'Whose it is.';
COMMENT ON COLUMN passkey.label IS 'What its owner calls it, such as "phone".';
COMMENT ON COLUMN passkey.credential_id IS 'The device''s own name for it. Gone once deleted. Kept out of the log.';
COMMENT ON COLUMN passkey.public_key IS 'What its signatures are checked with. Gone once deleted. Kept out of the log.';
COMMENT ON COLUMN passkey.sign_count IS 'How often the device says it was used. If it goes backwards, the key was copied. Many always say 0.';
COMMENT ON COLUMN passkey.is_backup_eligible IS 'It may be copied between its owner''s devices. Never changes.';
COMMENT ON COLUMN passkey.is_backed_up IS 'It has been.';
COMMENT ON COLUMN passkey.created_at IS 'When it was added.';
COMMENT ON COLUMN passkey.updated_at IS 'When it was last used or changed.';
COMMENT ON COLUMN passkey.deleted_at IS 'When it was removed.';
CALL exclude_from_log('passkey', 'credential_id', 'identifies a device, and not needed to explain a change');
CALL exclude_from_log('passkey', 'public_key', 'not needed to explain a change');
CALL shadow('passkey');

CREATE TABLE recovery_code (
  recovery_code_id uuid CONSTRAINT recovery_code_pk PRIMARY KEY DEFAULT uuidv7(),
  account_id       uuid NOT NULL CONSTRAINT recovery_code_account_fk REFERENCES account (account_id),
  code_hash        bytea NOT NULL CONSTRAINT recovery_code_hash_uq UNIQUE CONSTRAINT recovery_code_hash_ck CHECK (length(code_hash) = 32),
  created_at       timestamptz NOT NULL DEFAULT now(),
  used_at          timestamptz
);
CREATE INDEX recovery_code_account_ix ON recovery_code (account_id);
COMMENT ON TABLE recovery_code IS 'Codes that let an administrator add a passkey without having one. Each works once. Really deleted when replaced, and not logged.';
COMMENT ON COLUMN recovery_code.recovery_code_id IS 'The code.';
COMMENT ON COLUMN recovery_code.account_id IS 'Whose it is.';
COMMENT ON COLUMN recovery_code.code_hash IS 'SHA-256 of the code, which has 80 random bits.';
COMMENT ON COLUMN recovery_code.created_at IS 'When it was made.';
COMMENT ON COLUMN recovery_code.used_at IS 'When it was used, or null.';

ALTER TABLE session
  ADD COLUMN passkey_challenge bytea CONSTRAINT session_passkey_challenge_ck CHECK (length(passkey_challenge) = 32),
  ADD COLUMN passkey_challenge_expires_at timestamptz;
COMMENT ON COLUMN session.passkey_challenge IS 'What a passkey was last asked to sign here, until it answers. Each is used once.';
COMMENT ON COLUMN session.passkey_challenge_expires_at IS 'When that question stops counting: 5 minutes later.';
