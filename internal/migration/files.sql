CREATE TABLE flow.files (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    storage jsonb NOT NULL,
    record uuid REFERENCES flow.records,
    scope text NOT NULL CHECK(scope IN ('card','record','placement','service','instance')),
    target text NOT NULL,
    comment uuid REFERENCES flow.comments,
    author text NOT NULL,
    name text NOT NULL,
    media text NOT NULL,
    size integer NOT NULL CHECK(size > 0),
    expires timestamptz NOT NULL DEFAULT clock_timestamp() + interval '10 minutes',
    ready timestamptz,
    removed timestamptz,
    staged boolean NOT NULL DEFAULT true,
    purged boolean NOT NULL DEFAULT false,
    CHECK ((scope IN ('card','record','placement'))=(record IS NOT NULL)),
    CHECK (comment IS NULL OR (scope <> 'card' AND ready IS NOT NULL))
);
CREATE INDEX card_files ON flow.files(record,id) WHERE scope='card' AND ready IS NOT NULL AND removed IS NULL;
CREATE INDEX message_files ON flow.files(comment) WHERE comment IS NOT NULL AND removed IS NULL;
CREATE INDEX file_cleanup ON flow.files(expires) WHERE staged OR NOT purged;
ALTER TABLE flow.history
    DROP CONSTRAINT history_target,
    ADD COLUMN attachment uuid REFERENCES flow.files,
    ADD CONSTRAINT history_target CHECK (
        num_nonnulls(record, credential, subject, relation, comment, attachment) = 1
        AND (record IS NULL) = (version IS NULL)
    );
INSERT INTO flow.migrations(version) VALUES (9);
