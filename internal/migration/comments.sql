CREATE TABLE flow.comments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    scope text NOT NULL CHECK (scope IN ('instance','service','record','placement')),
    target text NOT NULL,
    record uuid REFERENCES flow.records,
    parent uuid REFERENCES flow.comments,
    root uuid NOT NULL REFERENCES flow.comments,
    actor text NOT NULL,
    content jsonb NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    version integer NOT NULL DEFAULT 1,
    pinned boolean NOT NULL DEFAULT false,
    resolved boolean NOT NULL DEFAULT false,
    deleted boolean NOT NULL DEFAULT false,
    CHECK ((scope='instance')=(target='')),
    CHECK ((scope IN ('record','placement'))=(record IS NOT NULL)),
    CHECK ((parent IS NULL)=(root=id)),
    CHECK (parent IS NULL OR NOT (resolved OR pinned))
);
CREATE INDEX comment_roots ON flow.comments(scope,target,id) WHERE parent IS NULL;
CREATE INDEX comment_replies ON flow.comments(parent,id) WHERE parent IS NOT NULL;
CREATE TABLE flow.reactions (
    comment uuid NOT NULL REFERENCES flow.comments,
    symbol text NOT NULL,
    actor text NOT NULL,
    PRIMARY KEY (comment,symbol,actor)
);
ALTER TABLE flow.history
    DROP CONSTRAINT history_target,
    ADD COLUMN comment uuid REFERENCES flow.comments,
    ADD CONSTRAINT history_target CHECK (
        num_nonnulls(record, credential, subject, relation, comment) = 1
        AND (record IS NULL) = (version IS NULL)
    );
INSERT INTO flow.migrations (version) VALUES (8);
