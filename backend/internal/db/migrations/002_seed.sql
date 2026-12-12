-- +goose Up

INSERT INTO users(email,username,password_hash) VALUES
 ('demo@example.test','demo','!seed-only-no-login')
ON CONFLICT(email) DO NOTHING;
INSERT INTO genres(slug,name) VALUES
 ('action','Экшен'),('fantasy','Фэнтези'),('isekai','Исекай'),('shounen','Сёнэн'),('comedy','Комедия')
ON CONFLICT(slug) DO NOTHING;
INSERT INTO studios(slug,name) VALUES ('studio-a','Kumo Dub'),('studio-b','Sora Voice')
ON CONFLICT(slug) DO NOTHING;
INSERT INTO titles(slug,title,description,poster_url,banner_url,format,status,country,year,rating,views_count,is_featured) VALUES
 ('starbound-chronicle','Хроники звёздного пути','Команда исследователей отправляется за пределы известной карты.','/media/posters/starbound.svg','/media/posters/starbound.svg','TV','ONGOING','Japan',2025,8.4,12000,true),
 ('clockwork-summer','Заводное лето','Тёплая история о городе, где время иногда делает паузы.','/media/posters/clockwork.svg','/media/posters/clockwork.svg','MOVIE','RELEASED','Japan',2024,7.9,8400,true),
 ('otherworld-cafe','Кафе на краю миров','Небольшое кафе становится точкой встречи необычных гостей.','/media/posters/cafe.svg','/media/posters/cafe.svg','ONA','ONGOING','Japan',2025,8.1,5600,false),
 ('paper-moon','Бумажная луна','Короткая история о художнице и её оживающих рисунках.','/media/posters/moon.svg','/media/posters/moon.svg','OVA','ANNOUNCED','Japan',2026,0,900,false)
ON CONFLICT(slug) DO NOTHING;
INSERT INTO title_genres(title_id,genre_id)
SELECT t.id,g.id FROM titles t CROSS JOIN genres g
WHERE (t.slug='starbound-chronicle' AND g.slug IN ('action','fantasy','shounen'))
 OR (t.slug='clockwork-summer' AND g.slug IN ('comedy','fantasy'))
 OR (t.slug='otherworld-cafe' AND g.slug IN ('isekai','comedy'))
 OR (t.slug='paper-moon' AND g.slug IN ('fantasy'))
ON CONFLICT DO NOTHING;
INSERT INTO episodes(title_id,number,name)
SELECT id,1,'Первый сигнал' FROM titles WHERE slug='starbound-chronicle'
ON CONFLICT DO NOTHING;
INSERT INTO episodes(title_id,number,name)
SELECT id,2,'За линией горизонта' FROM titles WHERE slug='starbound-chronicle'
ON CONFLICT DO NOTHING;
INSERT INTO episodes(title_id,number,name)
SELECT id,1,'Однажды летом' FROM titles WHERE slug='otherworld-cafe'
ON CONFLICT DO NOTHING;
INSERT INTO episode_variants(episode_id,kind,studio_id,hls_manifest_url,intro_start_sec,intro_end_sec,outro_start_sec,published_at)
SELECT e.id,k.kind,s.id,'/media/sample/master.m3u8',12,88,1300,now() - interval '1 hour'
FROM episodes e CROSS JOIN (VALUES('dub','studio-a'),('sub','studio-b')) k(kind,studio)
JOIN studios s ON s.slug=k.studio
WHERE (e.title_id=(SELECT id FROM titles WHERE slug='starbound-chronicle') AND e.number=1)
 OR (e.title_id=(SELECT id FROM titles WHERE slug='otherworld-cafe') AND e.number=1)
ON CONFLICT DO NOTHING;

INSERT INTO comments(title_id,user_id,body)
SELECT t.id,u.id,'Визуальный стиль очень атмосферный — жду продолжения!'
FROM titles t CROSS JOIN users u
WHERE t.slug='starbound-chronicle' AND u.username='demo'
AND NOT EXISTS (SELECT 1 FROM comments c WHERE c.title_id=t.id AND c.user_id=u.id);
INSERT INTO comments(title_id,user_id,body)
SELECT t.id,u.id,'Отличный уютный сюжет для вечернего просмотра.'
FROM titles t CROSS JOIN users u
WHERE t.slug='otherworld-cafe' AND u.username='demo'
AND NOT EXISTS (SELECT 1 FROM comments c WHERE c.title_id=t.id AND c.user_id=u.id);
