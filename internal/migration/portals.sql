CREATE TABLE flow.visits (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    parent uuid NOT NULL REFERENCES flow.placements(id),
    stage text NOT NULL,
    revision bigint NOT NULL REFERENCES flow.revisions(revision),
    completed timestamptz,
    departed timestamptz
);

CREATE UNIQUE INDEX current_visit ON flow.visits(parent) WHERE departed IS NULL;

CREATE TABLE flow.branches (
    visit uuid NOT NULL REFERENCES flow.visits(id),
    board text NOT NULL,
    child uuid NOT NULL REFERENCES flow.placements(id),
    watched jsonb NOT NULL,
    outcome text,
    reused boolean NOT NULL DEFAULT false,
    PRIMARY KEY (visit, board)
);

CREATE UNIQUE INDEX pending_branch ON flow.branches(child) WHERE outcome IS NULL;
INSERT INTO flow.migrations (version) VALUES (3);
