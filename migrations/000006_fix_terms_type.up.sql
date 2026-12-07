-- `terms` was created as INTEGER in 000001, but the application writes a bool
-- (store.Insert passes u.Terms), causing "unable to encode true into int4".
-- Convert the column to BOOLEAN.
ALTER TABLE identity_users
    ALTER COLUMN terms TYPE BOOLEAN USING (COALESCE(terms, 0) <> 0);
