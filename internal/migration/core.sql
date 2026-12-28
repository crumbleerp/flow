CREATE SCHEMA flow;
CREATE SCHEMA data;

CREATE TABLE flow.migrations (
    version integer PRIMARY KEY,
    applied timestamptz NOT NULL DEFAULT now()
);
INSERT INTO flow.migrations (version) VALUES (1);

CREATE TABLE flow.revisions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    revision bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    definition json NOT NULL,
    applied timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE flow.records (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    schema text NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    created timestamptz NOT NULL DEFAULT now(),
    updated timestamptz NOT NULL DEFAULT now(),
    archived timestamptz,
    deleted timestamptz,
    UNIQUE (id, schema)
);
