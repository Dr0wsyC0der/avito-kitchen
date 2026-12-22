-- name: Owner :one
SELECT restaurant_id FROM restaurant_api_keys WHERE digest=$1;

-- name: Queue :many
SELECT * FROM orders WHERE restaurant_id=$1 AND (sqlc.arg(filter)::text='' OR status=sqlc.arg(filter))
ORDER BY created_at DESC,id LIMIT sqlc.arg(amount) OFFSET sqlc.arg(skip);

-- name: Availability :exec
UPDATE restaurants SET is_open=$2 WHERE id=$1;

-- name: EditItem :execrows
UPDATE menu_items SET price=coalesce(sqlc.narg(price)::bigint,price),stopped=coalesce(sqlc.narg(stopped)::boolean,stopped)
WHERE id=$1 AND restaurant_id=$2;

-- name: SetStock :execrows
UPDATE menu_items SET stock_quantity=$3
WHERE id=$1 AND restaurant_id=$2;

-- name: LockVenue :exec
SELECT id FROM restaurants WHERE id=$1 FOR UPDATE;

-- name: Category :one
INSERT INTO menu_categories(restaurant_id,name) VALUES($1,$2)
ON CONFLICT(restaurant_id,name) DO UPDATE SET name=excluded.name RETURNING id;

-- name: PutItem :exec
INSERT INTO menu_items(restaurant_id,category_id,external_id,name,price,stock_quantity,stopped)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT(restaurant_id,external_id) DO UPDATE SET category_id=excluded.category_id,
 name=excluded.name,price=excluded.price,stock_quantity=excluded.stock_quantity,stopped=excluded.stopped;
