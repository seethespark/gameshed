-- Names that can't be used to pass messages (docs/online-safety).

-- shadow_column(t, col): gives a logged table's log a column the table has just gained. Call it after
-- the column's COMMENT. Until it is called, every write to the table fails.
CREATE PROCEDURE shadow_column(t regclass, col text)
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
  _log  text;
  _name text;
  _type text;
  _says text;
BEGIN
  SELECT n.nspname || '_log', c.relname || '_log', format_type(a.atttypid, a.atttypmod), col_description(t, a.attnum)
    INTO STRICT _log, _name, _type, _says
    FROM pg_class AS c JOIN pg_namespace AS n ON n.oid = c.relnamespace JOIN pg_attribute AS a ON a.attrelid = c.oid
   WHERE c.oid = t AND a.attname = col AND NOT a.attisdropped;
  EXECUTE format('ALTER TABLE %I.%I ADD COLUMN %I %s', _log, _name, col, _type);
  EXECUTE format('COMMENT ON COLUMN %I.%I.%I IS %L', _log, _name, col, _says);
END $$;

ALTER TABLE account ADD COLUMN is_nickname_locked boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN account.is_nickname_locked IS 'An administrator reset the nickname, and it can''t be changed until they allow it.';
CALL shadow_column('account', 'is_nickname_locked');

ALTER TABLE multiplayer_room_seat ADD COLUMN nickname text NOT NULL DEFAULT '-';
COMMENT ON COLUMN multiplayer_room_seat.nickname IS 'Personal, indirect. What they were called when they asked. It stays the same for the life of the room, unless an administrator resets it. "-" once they delete their account.';
