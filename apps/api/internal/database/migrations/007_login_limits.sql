-- +goose Up
CREATE TABLE login_rate_limits (
    scope text NOT NULL CHECK (scope IN ('account', 'network')),
    key_hash bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    attempts integer NOT NULL CHECK (attempts > 0),
    PRIMARY KEY (scope, key_hash)
);
CREATE INDEX login_rate_limits_expiry_idx ON login_rate_limits(expires_at);

-- +goose Down
DROP TABLE login_rate_limits;
