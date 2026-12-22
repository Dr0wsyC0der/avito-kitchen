-- name: Reserve :execrows
UPDATE menu_items i SET reserved_quantity=i.reserved_quantity+l.quantity
FROM order_items l WHERE l.order_id=$1 AND l.item_id=i.id AND l.limited
 AND i.stock_quantity-i.reserved_quantity>=l.quantity;

-- name: Settle :exec
WITH locked AS MATERIALIZED (
 SELECT i.id,l.quantity FROM menu_items i JOIN order_items l ON l.item_id=i.id
 WHERE l.order_id=$1 AND l.limited ORDER BY i.id FOR UPDATE OF i
)
UPDATE menu_items i
SET reserved_quantity=i.reserved_quantity-locked.quantity,
    stock_quantity=i.stock_quantity-CASE WHEN sqlc.arg(purchased)::boolean THEN locked.quantity ELSE 0 END
FROM locked WHERE i.id=locked.id;
