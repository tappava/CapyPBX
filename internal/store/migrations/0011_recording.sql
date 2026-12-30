-- Call recording: per-extension choice and the file of a recorded call.
-- The global settings live in settings (key recording).

-- default = follow the global setting, always = record every call,
-- never = never record calls of this extension
ALTER TABLE extensions ADD COLUMN record TEXT NOT NULL DEFAULT 'default';

-- path of the recording below the recordings directory ('' = none)
ALTER TABLE call_records ADD COLUMN recording TEXT NOT NULL DEFAULT '';
