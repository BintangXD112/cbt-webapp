-- +goose Up
CREATE UNIQUE INDEX users_username_case_insensitive_idx ON users(lower(username));
CREATE UNIQUE INDEX users_email_case_insensitive_idx ON users(lower(email)) WHERE email IS NOT NULL;
INSERT INTO application_settings(key,value) VALUES
    ('school_profile','{"name":"Sekolah CBT","timezone":"Asia/Jakarta","locale":"id-ID"}'::jsonb),
    ('monitoring_policy','{"require_fullscreen_default":false,"log_focus_changes_default":true,"log_clipboard_default":false}'::jsonb)
ON CONFLICT(key) DO NOTHING;

-- +goose Down
DELETE FROM application_settings WHERE key IN ('school_profile','monitoring_policy');
DROP INDEX IF EXISTS users_email_case_insensitive_idx;
DROP INDEX IF EXISTS users_username_case_insensitive_idx;
