-- name: LockKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(key)::text,0));

-- name: Replay :one
SELECT k.payload_hash,k.sealed_token,o.id,o.total FROM idempotency_keys k JOIN orders o ON o.id=k.order_id WHERE k.digest=$1;

-- name: Remember :exec
INSERT INTO idempotency_keys(digest,payload_hash,order_id,sealed_token) VALUES ($1,$2,$3,$4);

-- name: OpenVenue :one
SELECT is_open FROM restaurants WHERE id=$1 FOR SHARE;

-- name: LockItems :many
SELECT * FROM menu_items WHERE restaurant_id=$1 AND id=ANY(sqlc.arg(ids)::text[]::uuid[])
ORDER BY id FOR UPDATE;

-- name: InsertOrder :one
INSERT INTO orders(id,restaurant_id,guest_digest,address,status,total,deadline)
VALUES ($1,$2,$3,$4,'CREATED',$5,clock_timestamp()+sqlc.arg(ttl)::bigint * interval '1 millisecond') RETURNING *;

-- name: InsertLine :exec
INSERT INTO order_items(order_id,item_id,name,external_id,price,quantity,limited) VALUES ($1,$2,$3,$4,$5,$6,$7);

-- name: Record :exec
WITH history AS (
 INSERT INTO order_status_history(order_id,version,status,actor) VALUES ($1,$2,$3,$4)
 RETURNING order_id,version,changed_at
)
INSERT INTO outbox_events(order_id,version,occurred_at)
SELECT h.order_id,h.version,h.changed_at FROM history h
JOIN orders o ON o.id=h.order_id JOIN restaurants r ON r.id=o.restaurant_id
WHERE r.webhook_url<>'';

-- name: LockOrder :one
SELECT * FROM orders WHERE id=$1 FOR UPDATE;

-- name: FindOrder :one
SELECT * FROM orders WHERE id=$1;

-- name: UpdateOrder :one
UPDATE orders SET status=$2,reason=$3,version=version+1 WHERE id=$1 AND version=$4 RETURNING *;

-- name: Lines :many
SELECT * FROM order_items WHERE order_id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY item_id;

-- name: Changes :many
SELECT * FROM order_status_history WHERE order_id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY version;
