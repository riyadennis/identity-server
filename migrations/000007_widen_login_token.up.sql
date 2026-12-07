-- A VARCHAR(600) token overflows once the JWT carries iss/aud plus the RS256
-- signature ("value too long for type character varying(600)"). Use TEXT so the
-- stored token has no length ceiling.
ALTER TABLE login_tokens ALTER COLUMN token TYPE TEXT;
