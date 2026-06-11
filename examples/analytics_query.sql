-- Analytics query that benefits from DataBoost
-- This example shows aggregation across multiple tables
SELECT
  DATE(created_at) as date,
  COUNT(*) as total_records,
  COUNT(DISTINCT user_id) as unique_users,
  AVG(amount) as avg_amount,
  SUM(amount) as total_amount
FROM transactions
WHERE created_at >= DATE_SUB(CURRENT_DATE(), INTERVAL 30 DAY)
GROUP BY DATE(created_at)
ORDER BY date DESC
LIMIT 30