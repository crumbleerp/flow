CREATE TABLE flow.relations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    kind text NOT NULL,
    source uuid NOT NULL REFERENCES flow.records(id),
    target uuid NOT NULL REFERENCES flow.records(id),
    created timestamptz NOT NULL DEFAULT now(),
    deleted timestamptz,
    CHECK (source <> target)
);
CREATE UNIQUE INDEX active_relation ON flow.relations(kind,source,target) WHERE deleted IS NULL;
CREATE UNIQUE INDEX active_parent ON flow.relations(source) WHERE kind='parent' AND deleted IS NULL;
CREATE INDEX relation_source ON flow.relations(source,kind,id) WHERE deleted IS NULL;
CREATE INDEX relation_target ON flow.relations(target,kind,id) WHERE deleted IS NULL;

ALTER TABLE flow.history
    DROP CONSTRAINT history_target,
    ADD COLUMN relation uuid REFERENCES flow.relations,
    ADD CONSTRAINT history_target CHECK (
        num_nonnulls(record, credential, subject, relation) = 1
        AND (record IS NULL) = (version IS NULL)
    );
INSERT INTO flow.migrations (version) VALUES (7);
