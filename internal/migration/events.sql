ALTER TABLE flow.outbox
    ADD COLUMN cursor bigint,
    ADD COLUMN board text,
    ADD COLUMN stage text,
    ADD COLUMN placement uuid,
    ADD COLUMN visit uuid;

-- Legacy commands have no commit cursor. Preserve record versions and ordinals.
WITH ranked AS (
    SELECT o.id, row_number() OVER (ORDER BY h.record, h.version, o.ordinal) AS n
    FROM flow.outbox o JOIN flow.history h ON h.id = o.operation
)
UPDATE flow.outbox o SET cursor = ranked.n FROM ranked WHERE o.id = ranked.id;
ALTER TABLE flow.outbox ALTER COLUMN cursor SET NOT NULL;
CREATE UNIQUE INDEX event_cursor ON flow.outbox(cursor);
CREATE INDEX event_name_cursor ON flow.outbox(event, cursor);
CREATE INDEX event_board_cursor ON flow.outbox(board, stage, cursor);

CREATE TABLE flow.stream (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    cursor bigint NOT NULL CHECK (cursor >= 0)
);
INSERT INTO flow.stream(cursor) SELECT coalesce(max(cursor), 0) FROM flow.outbox;

CREATE TABLE flow.subscriptions (
    name text PRIMARY KEY,
    filter jsonb NOT NULL,
    cursor bigint NOT NULL CHECK (cursor >= 0),
    updated timestamptz NOT NULL DEFAULT now()
);
INSERT INTO flow.migrations (version) VALUES (4);
