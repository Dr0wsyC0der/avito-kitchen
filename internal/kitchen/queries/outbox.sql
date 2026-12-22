-- name: Claim :many
WITH batch AS (
 SELECT id FROM outbox_events WHERE state='pending' AND next_attempt_at<=now()
 AND (locked_until IS NULL OR locked_until<=now())
 ORDER BY next_attempt_at,id LIMIT sqlc.arg(amount) FOR UPDATE SKIP LOCKED
)
UPDATE outbox_events e SET lease=gen_random_uuid(),locked_until=now()+interval '30 seconds',attempts=e.attempts+1
FROM batch WHERE e.id=batch.id RETURNING e.*;

-- name: Finish :execrows
UPDATE outbox_events SET state=$3,last_error=$4,locked_until=NULL,
 next_attempt_at=clock_timestamp()+sqlc.arg(delay_ms)::bigint * interval '1 millisecond'
WHERE id=$1 AND lease=$2 AND state='pending' AND locked_until>clock_timestamp();

-- name: Due :many
SELECT id FROM orders WHERE status='CREATED' AND deadline<=now() ORDER BY deadline LIMIT 100;

-- name: CleanKeys :exec
DELETE FROM idempotency_keys WHERE digest IN (SELECT digest FROM idempotency_keys WHERE expires_at<=now() LIMIT 500);

-- name: CleanEvents :exec
DELETE FROM outbox_events WHERE id IN (SELECT id FROM outbox_events WHERE state='sent' AND occurred_at<now()-interval '7 days' LIMIT 500);

-- name: Depth :one
SELECT count(*)::bigint AS pending,coalesce(extract(epoch FROM now()-min(occurred_at)),0)::float8 AS age
FROM outbox_events WHERE state='pending';
