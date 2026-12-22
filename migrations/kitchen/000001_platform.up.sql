CREATE TABLE restaurants (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 name text NOT NULL,
 kind text NOT NULL,
 is_open boolean NOT NULL DEFAULT true,
 webhook_url text NOT NULL DEFAULT ''
);
CREATE TABLE restaurant_api_keys (
 digest bytea PRIMARY KEY,
 restaurant_id uuid NOT NULL REFERENCES restaurants
);
CREATE INDEX keys_owner ON restaurant_api_keys(restaurant_id);
CREATE TABLE menu_categories (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 restaurant_id uuid NOT NULL REFERENCES restaurants,
 name text NOT NULL,
 UNIQUE(restaurant_id, name),
 UNIQUE(restaurant_id, id)
);
CREATE TABLE menu_items (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 restaurant_id uuid NOT NULL REFERENCES restaurants,
 category_id uuid NOT NULL,
 external_id text NOT NULL,
 name text NOT NULL,
 price bigint NOT NULL CHECK(price>0),
 stock_quantity integer,
 reserved_quantity integer NOT NULL DEFAULT 0 CHECK(reserved_quantity>=0),
 stopped boolean NOT NULL DEFAULT false,
 FOREIGN KEY(restaurant_id, category_id) REFERENCES menu_categories(restaurant_id, id),
 UNIQUE(restaurant_id, external_id),
 CHECK(stock_quantity IS NOT NULL OR reserved_quantity=0),
 CHECK(stock_quantity>=reserved_quantity)
);
CREATE INDEX menu_category ON menu_items(restaurant_id,category_id);
CREATE TABLE orders (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 restaurant_id uuid NOT NULL REFERENCES restaurants,
 guest_digest bytea NOT NULL,
 address text NOT NULL,
 status text NOT NULL CHECK(status IN ('CREATED','ACCEPTED','REJECTED','CANCELLED','TIMED_OUT','COOKING','READY','IN_DELIVERY','DELIVERED')),
 reason text NOT NULL DEFAULT '',
 total bigint NOT NULL CHECK(total>0),
 version integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 deadline timestamptz NOT NULL
);
CREATE INDEX orders_owner ON orders(restaurant_id,created_at DESC,id);
CREATE INDEX due_orders ON orders(deadline) WHERE status='CREATED';
CREATE TABLE order_items (
 order_id uuid NOT NULL REFERENCES orders,
 item_id uuid NOT NULL REFERENCES menu_items,
 name text NOT NULL,
 external_id text NOT NULL,
 price bigint NOT NULL CHECK(price>0),
 quantity integer NOT NULL CHECK(quantity>0),
 limited boolean NOT NULL,
 PRIMARY KEY(order_id,item_id)
);
CREATE INDEX line_item ON order_items(item_id);
CREATE TABLE order_status_history (
 order_id uuid NOT NULL REFERENCES orders,
 version integer NOT NULL,
 status text NOT NULL,
 actor text NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(order_id,version)
);
CREATE TABLE idempotency_keys (
 digest bytea PRIMARY KEY,
 payload_hash bytea NOT NULL,
 order_id uuid NOT NULL UNIQUE REFERENCES orders,
 expires_at timestamptz NOT NULL DEFAULT now()+interval '24 hours'
);
CREATE INDEX expired_keys ON idempotency_keys(expires_at);
CREATE TABLE outbox_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 order_id uuid NOT NULL REFERENCES orders,
 version integer NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 locked_until timestamptz,
 lease uuid NOT NULL DEFAULT gen_random_uuid(),
 last_error text NOT NULL DEFAULT '',
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','sent','dead')),
 UNIQUE(order_id,version)
);
CREATE INDEX due_events ON outbox_events(next_attempt_at) WHERE state='pending';
