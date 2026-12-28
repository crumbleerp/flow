ALTER TABLE flow.history
    ALTER COLUMN record DROP NOT NULL,
    ALTER COLUMN version DROP NOT NULL,
    ADD COLUMN credential uuid REFERENCES flow.keys,
    ADD COLUMN subject uuid REFERENCES flow.identities,
    ADD CONSTRAINT history_target CHECK (
        num_nonnulls(record, credential, subject) = 1
        AND (record IS NULL) = (version IS NULL)
    );
INSERT INTO flow.migrations (version) VALUES (6);
