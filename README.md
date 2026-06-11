# Vanadium - Spanner DataBoost CLI Tool

A command-line tool to execute Google Cloud Spanner queries with DataBoost support and execution plan analysis.

## Features

- Execute Spanner queries with DataBoost support
- Show query execution plans
- Read SQL from files or command line arguments
- Flexible configuration via flags or environment variables

## Installation

```bash
go build -o vanadium cmd/main.go
```

## Usage

### Basic Query Execution

```bash
# Using command line arguments
./vanadium --project my-project --instance my-instance --database my-db "SELECT * FROM users LIMIT 10"

# Using SQL file
./vanadium --project my-project --instance my-instance --database my-db --file query.sql
```

### Environment Variables

Set environment variables to avoid repeating connection parameters:

```bash
export SPANNER_PROJECT=my-project
export SPANNER_INSTANCE=my-instance
export SPANNER_DATABASE=my-database

# Now you can run queries without specifying connection details
./vanadium "SELECT COUNT(*) FROM users"
./vanadium --file complex_query.sql
```

### Query Execution Plan

Use the `--explain` flag to view query execution plans:

```bash
./vanadium --explain --file analytics_query.sql
```

### DataBoost Control

DataBoost is enabled by default. To disable it:

```bash
./vanadium --databoost=false "SELECT * FROM large_table"
```

## Command Line Options

| Flag | Short | Description | Environment Variable |
|------|--------|-------------|---------------------|
| `--project` | | Google Cloud Project ID | `SPANNER_PROJECT` |
| `--instance` | | Spanner Instance ID | `SPANNER_INSTANCE` |
| `--database` | | Spanner Database ID | `SPANNER_DATABASE` |
| `--file` | `-f` | SQL file to execute | |
| `--explain` | `-e` | Show execution plan | |
| `--databoost` | `-d` | Enable DataBoost (default: true) | |

## Examples

### Example 1: Simple Query
```bash
./vanadium --project my-project --instance my-instance --database my-db \
  "SELECT singer_id, first_name, last_name FROM singers ORDER BY last_name LIMIT 5"
```

### Example 2: Analytics Query with DataBoost
```bash
# Execute with DataBoost (default) - queries are automatically partitioned and executed in parallel
./vanadium --file analytics.sql

# Show execution plan for the same query
./vanadium --file analytics.sql --explain
```

### Example 3: Using Environment Variables
```bash
export SPANNER_PROJECT=my-project
export SPANNER_INSTANCE=my-instance
export SPANNER_DATABASE=my-database

./vanadium "SELECT COUNT(*) as total_albums FROM albums"
```

## SQL File Format

SQL files should contain a single SQL statement:

```sql
-- analytics.sql
SELECT
  venue_id,
  COUNT(*) as concert_count,
  SUM(ticket_sales) as total_sales
FROM concerts
WHERE concert_date >= '2024-01-01'
GROUP BY venue_id
ORDER BY total_sales DESC
LIMIT 10
```

## Authentication

This tool uses Google Cloud Application Default Credentials. Make sure you're authenticated:

```bash
# Authenticate with your user account
gcloud auth application-default login

# Or use a service account key
export GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account-key.json
```

## Performance Notes

- **DataBoost**: When enabled (default), queries use `PartitionQueryWithOptions` with independent compute resources and parallel execution across partitions, which can provide significantly better performance for analytical workloads but may incur additional costs. The tool automatically partitions the query and executes partitions in parallel.
- **Regular Execution**: When DataBoost is disabled (`--databoost=false`), queries use the standard single-partition execution method.
- **Large Result Sets**: The tool displays all results in memory, so be cautious with queries that return very large result sets.
- **Parallel Processing**: DataBoost mode uses Go routines to execute query partitions in parallel, maximizing throughput for analytical queries.

## Dependencies

- `cloud.google.com/go/spanner` - Google Cloud Spanner client library
- `github.com/spf13/cobra` - CLI framework
- `github.com/spf13/viper` - Configuration management

## License

See LICENSE file for details.
