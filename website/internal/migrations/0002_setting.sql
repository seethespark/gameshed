-- Settings (docs/data-design.md): declared in code, reconciled in, every value encrypted.

CREATE TABLE setting (
  setting_key     text CONSTRAINT setting_pk PRIMARY KEY CONSTRAINT setting_key_ck CHECK (setting_key ~ '^[a-z][a-z0-9_]{1,63}$'),
  value_encrypted bytea NOT NULL CONSTRAINT setting_value_encrypted_ck CHECK (length(value_encrypted) BETWEEN 1 AND 65536),
  value_ending    text CONSTRAINT setting_value_ending_ck CHECK (char_length(value_ending) = 4),
  is_secret       boolean NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  deleted_at      timestamptz
);
COMMENT ON TABLE setting IS 'How this copy of Game Shed is configured. Keys are declared in code.';
COMMENT ON COLUMN setting.setting_key IS 'The declared key.';
COMMENT ON COLUMN setting.value_encrypted IS 'Nonce and AES-256-GCM ciphertext, base64. Kept out of the log.';
COMMENT ON COLUMN setting.value_ending IS 'The last 4 characters, readable, to tell one value from another. Null if the value is 10 characters or shorter. Kept out of the log.';
COMMENT ON COLUMN setting.is_secret IS 'True if the value is never shown again once saved.';
COMMENT ON COLUMN setting.created_at IS 'When the key was first stored.';
COMMENT ON COLUMN setting.updated_at IS 'When the row last changed.';
COMMENT ON COLUMN setting.deleted_at IS 'When the setting was retired (soft delete).';
CALL exclude_from_log('setting', 'value_encrypted', 'encrypted values, some of them secrets');
CALL exclude_from_log('setting', 'value_ending', 'part of a value that may be a secret');
CALL shadow('setting');
