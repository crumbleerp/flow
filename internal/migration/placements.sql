CREATE TABLE flow.placements (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    record uuid NOT NULL REFERENCES flow.records(id),
    board text NOT NULL,
    stage text NOT NULL,
    position numeric NOT NULL,
    local jsonb NOT NULL DEFAULT '{}',
    completed timestamptz
);

CREATE UNIQUE INDEX active_record ON flow.placements(record, board)
    WHERE completed IS NULL;
CREATE UNIQUE INDEX active_position ON flow.placements(board, stage, position)
    WHERE completed IS NULL;

CREATE TABLE flow.history (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    record uuid NOT NULL REFERENCES flow.records(id),
    version bigint NOT NULL,
    actor text NOT NULL,
    changes jsonb NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    UNIQUE (record, version)
);

CREATE TABLE flow.outbox (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    operation uuid NOT NULL REFERENCES flow.history(id),
    ordinal integer NOT NULL,
    event text NOT NULL,
    payload jsonb NOT NULL,
    delivered timestamptz,
    UNIQUE (operation, ordinal)
);
INSERT INTO flow.migrations (version) VALUES (2);
