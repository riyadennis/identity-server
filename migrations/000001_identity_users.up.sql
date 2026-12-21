CREATE TABLE IF NOT EXISTS identity_users (
    id VARCHAR(64) PRIMARY KEY,
    first_name VARCHAR(100),
    last_name VARCHAR(100),
    email VARCHAR(120),
    password VARCHAR(500),
    company VARCHAR(64),
    post_code VARCHAR(64),
    terms INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER identity_users_set_updated_at
    BEFORE UPDATE ON identity_users
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
