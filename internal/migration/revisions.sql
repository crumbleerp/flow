ALTER TABLE flow.revisions ADD COLUMN transition bytea;
INSERT INTO flow.migrations(version) VALUES (10);
