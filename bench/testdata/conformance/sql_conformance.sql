-- SQL conformance (PostgreSQL + ANSI)
-- <- comment
SELECT id, name, x+1+-- trailing comment
-- <- keyword
--                   ^^^^^^^^^^^^^^^^^^^ comment
  'it''s ok' AS label,
--   ^^ escape
--           ^^ keyword
  $$raw 'quoted' body$$::text
--^^^^^^^^^^^^^^^^^^^^^ string
--                       ^^^^ type
FROM users WHERE active = TRUE;
-- <- keyword
--         ^^^^^ keyword
--                        ^^^^ boolean
