package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"go-route-optimizer/internal/evaluation"
)

func runBenchmark(args []string) error {
	flags := flag.NewFlagSet("benchmark", flag.ContinueOnError)
	maps := flags.String("maps", "data/grid-10x10.osm,data/grid-25x25.osm", "comma-separated OSM XML files, smallest first")
	pairs := flags.Int("pairs", 50, "origin-destination pairs per map (Dijkstra vs A*)")
	clients := flags.String("clients", "5,8,10,12,20,50", "comma-separated numbers of delivery points")
	vehicles := flags.String("vehicles", "2,3,5", "comma-separated fleet sizes for the VRP")
	minDemand := flags.Int("min-demand", 1, "minimum customer demand")
	maxDemand := flags.Int("max-demand", 10, "maximum customer demand")
	repeats := flags.Int("repeats", 5, "repetitions per timing (median is reported)")
	exact := flags.Int("exact-limit", 12, fmt.Sprintf("max clients solved exactly with Held-Karp (<= %d)", evaluation.MaxExactClients))
	seed := flags.Int64("seed", 1, "random seed for pairs, customers and demands")
	out := flags.String("out", "results", "output directory for CSV files")
	quiet := flags.Bool("quiet", false, "do not print progress")
	if err := flags.Parse(args); err != nil {
		return err
	}

	clientCounts, err := parseInts(*clients)
	if err != nil {
		return fmt.Errorf("-clients: %w", err)
	}
	fleets, err := parseInts(*vehicles)
	if err != nil {
		return fmt.Errorf("-vehicles: %w", err)
	}
	config := evaluation.Config{
		Maps: splitList(*maps), Pairs: *pairs, ClientCounts: clientCounts, Vehicles: fleets,
		MinDemand: *minDemand, MaxDemand: *maxDemand, Repeats: *repeats, ExactLimit: *exact, Seed: *seed,
	}

	var log io.Writer = os.Stderr
	if *quiet {
		log = io.Discard
	}
	report, err := evaluation.Run(config, log)
	if err != nil {
		return err
	}
	if err := report.WriteDir(*out); err != nil {
		return err
	}
	printSummary(os.Stdout, report)
	fmt.Printf("\nCSV written to %s/\n", *out)
	return nil
}

// printSummary affiche des tableaux agrégés ; le détail est dans les CSV.
func printSummary(w io.Writer, report *evaluation.Report) {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	defer table.Flush()

	fmt.Fprintln(table, "\nShortest paths (median over pairs)\t\t\t\t\t")
	fmt.Fprintln(table, "map\tnodes\talgorithm\texpanded\ttime_us\t")
	for _, key := range sortedKeys(groupPaths(report.ShortestPaths)) {
		rows := groupPaths(report.ShortestPaths)[key]
		var expanded, times []float64
		for _, r := range rows {
			expanded = append(expanded, float64(r.Expanded))
			times = append(times, float64(r.Time.Nanoseconds())/1e3)
		}
		fmt.Fprintf(table, "%s\t%d\t%s\t%.0f\t%.1f\t\n", rows[0].Map, rows[0].Nodes, rows[0].Algorithm, median(expanded), median(times))
	}

	fmt.Fprintln(table, "\nTSP\t\t\t\t\t\t")
	fmt.Fprintln(table, "map\tclients\tmethod\tdistance_m\tgap_%\ttime_us\t")
	for _, r := range report.TSP {
		fmt.Fprintf(table, "%s\t%d\t%s\t%.0f\t%.2f\t%.1f\t\n", r.Map, r.Clients, r.Method, r.Distance, r.GapPercent, float64(r.Time.Nanoseconds())/1e3)
	}

	fmt.Fprintln(table, "\nVRP\t\t\t\t\t\t\t\t")
	fmt.Fprintln(table, "map\tclients\tvehicles\tmethod\tdistance_m\tused\tfeasible\ttime_us\t")
	for _, r := range report.VRP {
		fmt.Fprintf(table, "%s\t%d\t%d\t%s\t%.0f\t%d\t%v\t%.1f\t\n", r.Map, r.Clients, r.Vehicles, r.Method, r.Distance, r.VehiclesUsed, r.Feasible, float64(r.Time.Nanoseconds())/1e3)
	}

	if len(report.Skipped) > 0 {
		fmt.Fprintln(table, "\nSkipped:\t")
		for _, s := range report.Skipped {
			fmt.Fprintf(table, "  %s\t\n", s)
		}
	}
	fmt.Fprintf(table, "\nTotal time: %v\t\n", time.Since(report.Started).Round(time.Millisecond))
}

func groupPaths(rows []evaluation.ShortestPathRow) map[string][]evaluation.ShortestPathRow {
	groups := map[string][]evaluation.ShortestPathRow{}
	for _, r := range rows {
		key := fmt.Sprintf("%08d %s", r.Nodes, r.Algorithm)
		groups[key] = append(groups[key], r)
	}
	return groups
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle-1] + values[middle]) / 2
}

func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func parseInts(value string) ([]int, error) {
	var numbers []int
	for _, item := range splitList(value) {
		n, err := strconv.Atoi(item)
		if err != nil {
			return nil, err
		}
		numbers = append(numbers, n)
	}
	return numbers, nil
}
