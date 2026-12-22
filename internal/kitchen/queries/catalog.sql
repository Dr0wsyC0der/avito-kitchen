-- name: Venues :many
SELECT * FROM restaurants
WHERE strpos(lower(name),lower(sqlc.arg(term)::text))>0
 AND (sqlc.arg(kind)::text='' OR kind=sqlc.arg(kind))
 AND (sqlc.narg(opened)::boolean IS NULL OR is_open=sqlc.narg(opened))
ORDER BY name,id LIMIT sqlc.arg(amount) OFFSET sqlc.arg(skip);

-- name: Venue :one
SELECT * FROM restaurants WHERE id=$1;

-- name: Products :many
SELECT i.*,c.name AS category
FROM menu_items i JOIN menu_categories c ON c.id=i.category_id
WHERE (sqlc.arg(owner)::text='' OR i.restaurant_id=nullif(sqlc.arg(owner),'')::uuid)
 AND strpos(lower(i.name),lower(sqlc.arg(term)::text))>0
 AND (sqlc.arg(category)::text='' OR c.name=sqlc.arg(category))
ORDER BY c.name,i.name,i.id LIMIT sqlc.arg(amount) OFFSET sqlc.arg(skip);
