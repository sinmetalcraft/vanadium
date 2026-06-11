-- Complex query for execution plan analysis
-- This query uses joins and subqueries to demonstrate plan visualization
SELECT
  u.user_id,
  u.name,
  u.email,
  profile.total_orders,
  profile.total_spent,
  recent.last_order_date
FROM users u
JOIN (
  SELECT
    user_id,
    COUNT(*) as total_orders,
    SUM(amount) as total_spent
  FROM orders
  WHERE status = 'completed'
  GROUP BY user_id
) profile ON u.user_id = profile.user_id
JOIN (
  SELECT
    user_id,
    MAX(created_at) as last_order_date
  FROM orders
  WHERE status = 'completed'
  GROUP BY user_id
) recent ON u.user_id = recent.user_id
WHERE profile.total_spent > 1000
ORDER BY profile.total_spent DESC
LIMIT 100