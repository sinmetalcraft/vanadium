package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"

	"cloud.google.com/go/spanner"
	"github.com/apstndb/spannerplan/plantree/reference"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"google.golang.org/api/iterator"
)

var (
	projectID  string
	instanceID string
	databaseID string
	sqlFile    string
	explain    bool
	dataBoost  bool
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "vanadium",
		Short: "Spanner DataBoost CLI Tool",
		Long:  "A CLI tool to execute Spanner queries with DataBoost support and explain plans.",
		Run:   runQuery,
	}

	// Add flags
	rootCmd.Flags().StringVar(&projectID, "project", "", "Google Cloud Project ID")
	rootCmd.Flags().StringVar(&instanceID, "instance", "", "Spanner Instance ID")
	rootCmd.Flags().StringVar(&databaseID, "database", "", "Spanner Database ID")
	rootCmd.Flags().StringVarP(&sqlFile, "file", "f", "", "SQL file to execute")
	rootCmd.Flags().BoolVarP(&explain, "explain", "e", false, "Show execution plan")
	rootCmd.Flags().BoolVarP(&dataBoost, "databoost", "d", true, "Enable DataBoost (default: true)")

	// Bind flags to viper
	viper.BindPFlag("project", rootCmd.Flags().Lookup("project"))
	viper.BindPFlag("instance", rootCmd.Flags().Lookup("instance"))
	viper.BindPFlag("database", rootCmd.Flags().Lookup("database"))

	// Set environment variable prefixes
	viper.SetEnvPrefix("SPANNER")
	viper.AutomaticEnv()

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runQuery(cmd *cobra.Command, args []string) {
	ctx := context.Background()

	// Get configuration values (flags take precedence over env vars)
	if projectID == "" {
		projectID = viper.GetString("project")
	}
	if instanceID == "" {
		instanceID = viper.GetString("instance")
	}
	if databaseID == "" {
		databaseID = viper.GetString("database")
	}

	// Validate required parameters
	if projectID == "" || instanceID == "" || databaseID == "" {
		fmt.Fprintf(os.Stderr, "Error: Project ID, Instance ID, and Database ID are required\n")
		fmt.Fprintf(os.Stderr, "Use flags: --project, --instance, --database\n")
		fmt.Fprintf(os.Stderr, "Or environment variables: SPANNER_PROJECT, SPANNER_INSTANCE, SPANNER_DATABASE\n")
		os.Exit(1)
	}

	// Read SQL from file or stdin
	var sqlQuery string
	var err error

	if sqlFile != "" {
		sqlBytes, err := os.ReadFile(sqlFile)
		if err != nil {
			log.Fatalf("Error reading SQL file %s: %v", sqlFile, err)
		}
		sqlQuery = string(sqlBytes)
	} else if len(args) > 0 {
		sqlQuery = strings.Join(args, " ")
	} else {
		fmt.Fprintf(os.Stderr, "Error: SQL query is required\n")
		fmt.Fprintf(os.Stderr, "Use --file flag to specify a SQL file or provide SQL as arguments\n")
		os.Exit(1)
	}

	// Trim whitespace
	sqlQuery = strings.TrimSpace(sqlQuery)
	if sqlQuery == "" {
		fmt.Fprintf(os.Stderr, "Error: SQL query cannot be empty\n")
		os.Exit(1)
	}

	fmt.Printf("Connecting to Spanner...\n")
	fmt.Printf("Project: %s\n", projectID)
	fmt.Printf("Instance: %s\n", instanceID)
	fmt.Printf("Database: %s\n", databaseID)
	fmt.Printf("DataBoost: %t\n", dataBoost)

	// Create database string
	database := fmt.Sprintf("projects/%s/instances/%s/databases/%s", projectID, instanceID, databaseID)

	// Create Spanner client with DataBoost option
	var client *spanner.Client
	if dataBoost {
		config := spanner.ClientConfig{
			QueryOptions: spanner.QueryOptions{
				DataBoostEnabled: true,
			},
		}
		client, err = spanner.NewClientWithConfig(ctx, database, config)
	} else {
		client, err = spanner.NewClient(ctx, database)
	}

	if err != nil {
		log.Fatalf("Failed to create Spanner client: %v", err)
	}
	defer client.Close()

	if explain {
		// Execute query plan
		fmt.Printf("\nAnalyzing query execution plan...\n")
		fmt.Printf("SQL: %s\n\n", sqlQuery)

		stmt := spanner.Statement{SQL: sqlQuery}
		queryPlan, err := client.Single().AnalyzeQuery(ctx, stmt)
		if err != nil {
			log.Fatalf("Failed to analyze query: %v", err)
		}

		// Use spannerplan library to render the execution plan
		// Reference: https://github.com/sinmetalcraft/tungstrix/pull/1/changes
		planOutput, err := reference.RenderTreeTable(
			queryPlan.PlanNodes,
			reference.RenderModeAuto,
			reference.FormatTraditional,
			0, // wrapWidth: 0 means no wrapping
		)
		if err != nil {
			log.Fatalf("Failed to render query plan: %v", err)
		}

		fmt.Println("Execution Plan:")
		fmt.Println("================")
		fmt.Println(planOutput)
	} else {
		// Execute query
		fmt.Printf("\nExecuting query...\n")
		fmt.Printf("SQL: %s\n\n", sqlQuery)

		if dataBoost {
			// Use DataBoost with PartitionQuery
			executeWithDataBoost(ctx, client, sqlQuery)
		} else {
			// Use regular query execution
			executeRegularQuery(ctx, client, sqlQuery)
		}
	}
}

// executeRegularQuery executes a query using the regular Spanner client
func executeRegularQuery(ctx context.Context, client *spanner.Client, sqlQuery string) {
	stmt := spanner.Statement{SQL: sqlQuery}
	iter := client.Single().Query(ctx, stmt)
	defer iter.Stop()

	processQueryResults(iter)
}

// executeWithDataBoost executes a query using DataBoost with PartitionQuery
func executeWithDataBoost(ctx context.Context, client *spanner.Client, sqlQuery string) {
	// Create a batch read-only transaction
	txn, err := client.BatchReadOnlyTransaction(ctx, spanner.StrongRead())
	if err != nil {
		log.Fatalf("Failed to create BatchReadOnlyTransaction: %v", err)
	}
	defer txn.Close()

	// Partition the query for DataBoost execution
	stmt := spanner.Statement{SQL: sqlQuery}
	partitions, err := txn.PartitionQueryWithOptions(ctx, stmt, spanner.PartitionOptions{}, spanner.QueryOptions{DataBoostEnabled: true})
	if err != nil {
		log.Fatalf("Failed to partition query: %v", err)
	}

	fmt.Printf("Query partitioned into %d partitions for DataBoost execution\n\n", len(partitions))

	// Execute partitions in parallel and collect results
	var wg sync.WaitGroup
	resultChan := make(chan []*spanner.Row, len(partitions))
	errChan := make(chan error, len(partitions))

	for _, partition := range partitions {
		wg.Add(1)
		go func(p *spanner.Partition) {
			defer wg.Done()

			iter := txn.Execute(ctx, p)
			defer iter.Stop()

			var rows []*spanner.Row
			for {
				row, err := iter.Next()
				if err == iterator.Done {
					break
				}
				if err != nil {
					errChan <- err
					return
				}
				rows = append(rows, row)
			}
			resultChan <- rows
		}(partition)
	}

	// Wait for all partitions to complete
	go func() {
		wg.Wait()
		close(resultChan)
		close(errChan)
	}()

	// Check for errors
	select {
	case err := <-errChan:
		if err != nil {
			log.Fatalf("Failed to execute partition: %v", err)
		}
	default:
	}

	// Collect and display all results
	var allRows []*spanner.Row
	for rows := range resultChan {
		allRows = append(allRows, rows...)
	}

	// Display results using the first row to get column info
	if len(allRows) > 0 {
		displayResults(allRows)
	} else {
		fmt.Println("No results found.")
	}
}

// processQueryResults processes and displays results from a regular query iterator
func processQueryResults(iter *spanner.RowIterator) {
	// Print column headers
	row, err := iter.Next()
	if err == iterator.Done {
		fmt.Println("No results found.")
		return
	}
	if err != nil {
		log.Fatalf("Failed to execute query: %v", err)
	}

	columnNames := row.ColumnNames()
	fmt.Printf("Results:\n")
	fmt.Println(strings.Repeat("=", 50))

	// Print header
	for i, name := range columnNames {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(name)
	}
	fmt.Println()

	// Print separator
	for i := range columnNames {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(strings.Repeat("-", len(columnNames[i])))
	}
	fmt.Println()

	// Print first row
	values := make([]interface{}, len(columnNames))
	ptrs := make([]interface{}, len(columnNames))
	for i := range values {
		ptrs[i] = &values[i]
	}

	err = row.Columns(ptrs...)
	if err != nil {
		log.Fatalf("Failed to read row: %v", err)
	}

	printRow(values)
	rowCount := 1

	// Print remaining rows
	for {
		row, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			log.Fatalf("Failed to read row: %v", err)
		}

		err = row.Columns(ptrs...)
		if err != nil {
			log.Fatalf("Failed to read row: %v", err)
		}

		printRow(values)
		rowCount++
	}

	fmt.Printf("\nTotal rows: %d\n", rowCount)
}

// displayResults displays results from DataBoost execution
func displayResults(rows []*spanner.Row) {
	if len(rows) == 0 {
		fmt.Println("No results found.")
		return
	}

	columnNames := rows[0].ColumnNames()
	fmt.Printf("Results:\n")
	fmt.Println(strings.Repeat("=", 50))

	// Print header
	for i, name := range columnNames {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(name)
	}
	fmt.Println()

	// Print separator
	for i := range columnNames {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(strings.Repeat("-", len(columnNames[i])))
	}
	fmt.Println()

	// Print all rows
	values := make([]interface{}, len(columnNames))
	ptrs := make([]interface{}, len(columnNames))
	for i := range values {
		ptrs[i] = &values[i]
	}

	for _, row := range rows {
		err := row.Columns(ptrs...)
		if err != nil {
			log.Fatalf("Failed to read row: %v", err)
		}
		printRow(values)
	}

	fmt.Printf("\nTotal rows: %d\n", len(rows))
}

// printRow prints a single row of values
func printRow(values []interface{}) {
	for i, val := range values {
		if i > 0 {
			fmt.Print("\t")
		}
		if val == nil {
			fmt.Print("NULL")
		} else {
			fmt.Printf("%v", val)
		}
	}
	fmt.Println()
}
