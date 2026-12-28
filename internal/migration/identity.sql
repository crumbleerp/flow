CREATE TABLE flow.identities (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    namespace text NOT NULL,
    external text NOT NULL CHECK (external <> ''),
    profile jsonb NOT NULL DEFAULT '{}',
    roles text[] NOT NULL DEFAULT '{}',
    UNIQUE (namespace, external)
);

CREATE TABLE flow.keys (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    digest bytea UNIQUE NOT NULL,
    name text NOT NULL,
    service text NOT NULL DEFAULT '',
    subject uuid REFERENCES flow.identities,
    issuer uuid REFERENCES flow.keys,
    roles text[] NOT NULL,
    assign boolean NOT NULL DEFAULT false,
    created timestamptz NOT NULL DEFAULT now(),
    expires timestamptz,
    revoked timestamptz,
    CHECK (subject IS NULL OR (expires IS NOT NULL AND NOT assign))
);
CREATE INDEX key_issuer ON flow.keys(issuer);
CREATE INDEX key_subject ON flow.keys(subject);
INSERT INTO flow.migrations (version) VALUES (5);
