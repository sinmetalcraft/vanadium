-- Simple query to get basic table information
SELECT
  table_name,
  spanner_state
FROM information_schema.tables
WHERE table_catalog = ''
  AND table_schema = ''
ORDER BY table_name