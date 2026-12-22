BEGIN;
INSERT INTO restaurants(id,name,kind,is_open,webhook_url) VALUES
 ('10000000-0000-4000-8000-000000000001','Лист','cafe',true,'http://restaurant:8080/webhooks/orders'),
 ('10000000-0000-4000-8000-000000000002','Лавка','shop',true,''),
 ('10000000-0000-4000-8000-000000000003','Закат','restaurant',false,'')
ON CONFLICT DO NOTHING;
INSERT INTO restaurant_api_keys VALUES
 (sha256('demo-leaf'::bytea),'10000000-0000-4000-8000-000000000001'),
 (sha256('demo-shop'::bytea),'10000000-0000-4000-8000-000000000002'),
 (sha256('demo-sunset'::bytea),'10000000-0000-4000-8000-000000000003')
ON CONFLICT DO NOTHING;
INSERT INTO menu_categories(id,restaurant_id,name) VALUES
 ('20000000-0000-4000-8000-000000000001','10000000-0000-4000-8000-000000000001','Напитки'),
 ('20000000-0000-4000-8000-000000000002','10000000-0000-4000-8000-000000000001','Выпечка'),
 ('20000000-0000-4000-8000-000000000003','10000000-0000-4000-8000-000000000002','Фрукты')
ON CONFLICT DO NOTHING;
INSERT INTO menu_items(id,restaurant_id,category_id,external_id,name,price,stock_quantity,stopped)
SELECT ('30000000-0000-4000-8000-00000000000'||n)::uuid,c.restaurant_id,c.id,sku,label,cost,qty,stop
FROM (VALUES (1,1,'tea','Чай',15000,NULL::integer,false),
 (2,2,'bun','Булочка',9000,5,false),
 (3,1,'coffee','Кофе',25000,20,true),
 (4,2,'pie','Пирог',50000,0,false),
 (5,3,'apple','Яблоко',6000,30,false)) AS seed(n,category,sku,label,cost,qty,stop)
JOIN menu_categories c ON c.id=('20000000-0000-4000-8000-00000000000'||category)::uuid
ON CONFLICT DO NOTHING;
COMMIT;
