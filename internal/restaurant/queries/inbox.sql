-- name: Receive :execrows
INSERT INTO inbox(event_id) VALUES($1) ON CONFLICT DO NOTHING;

-- name: Save :exec
INSERT INTO tickets(id,version,status,snapshot,created_at) VALUES($1,$2,$3,$4,$5)
ON CONFLICT(id) DO UPDATE SET version=excluded.version,status=excluded.status,snapshot=excluded.snapshot
WHERE tickets.version<excluded.version;

-- name: List :many
SELECT snapshot FROM tickets WHERE (sqlc.arg(filter)::text='' OR status=sqlc.arg(filter))
ORDER BY created_at,id LIMIT sqlc.arg(amount) OFFSET sqlc.arg(skip);

-- name: Inspect :one
SELECT snapshot FROM tickets WHERE id=$1;
