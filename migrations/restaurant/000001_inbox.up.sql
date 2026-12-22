CREATE TABLE inbox (
 event_id uuid PRIMARY KEY,
 received_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE tickets (
 id uuid PRIMARY KEY,
 version integer NOT NULL CHECK(version>0),
 status text NOT NULL,
 snapshot jsonb NOT NULL,
 created_at timestamptz NOT NULL
);
CREATE INDEX tickets_status ON tickets(status,created_at,id);
