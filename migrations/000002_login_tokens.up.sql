CREATE TABLE IF NOT EXISTS login_tokens (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(100),
    token VARCHAR(600),
    ttl VARCHAR(120),
    expiry TIMESTAMPTZ,
    last_used TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER login_tokens_set_updated_at
    BEFORE UPDATE ON login_tokens
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
