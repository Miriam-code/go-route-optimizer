package main

import (
	"flag"
	"fmt"
	"io"
	"time"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
)

type routeOutput struct {
	Map       string         `json:"map"`
	Algorithm string         `json:"algorithm"`
	From      resolvedPoint  `json:"from"`
	To        resolvedPoint  `json:"to"`
	Status    string         `json:"status"` // found | unreachable
	Distance  float64        `json:"distance_m"`
	Path      []graph.NodeID `json:"path"`
	Expanded  int            `json:"expanded_nodes"`
	ImportMs  float64        `json:"import_ms"`
	ComputeMs float64        `json:"compute_ms"`
}

func runRoute(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("route", flag.ContinueOnError)
	mapPath := flags.String("map", "", "OSM XML map (required)")
	from := flags.String("from", "", "origin: node id or lat,lon (required)")
	to := flags.String("to", "", "destination: node id or lat,lon (required)")
	algorithm := flags.String("algorithm", "astar", "dijkstra or astar")
	fullPath := flags.Bool("full-path", false, "print every node of the path")
	asJSON := flags.Bool("json", false, "print the result as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}

	run := map[string]func(*graph.Graph, graph.NodeID, graph.NodeID) (shortestpath.Result, error){
		"dijkstra": shortestpath.DijkstraTo,
		"astar":    shortestpath.AStar,
	}[*algorithm]
	if run == nil {
		return fmt.Errorf("-algorithm must be dijkstra or astar, got %q", *algorithm)
	}
	if *from == "" || *to == "" {
		return fmt.Errorf("-from and -to are required")
	}
	fromSpec, err := parsePoint(*from)
	if err != nil {
		return fmt.Errorf("-from: %w", err)
	}
	toSpec, err := parsePoint(*to)
	if err != nil {
		return fmt.Errorf("-to: %w", err)
	}

	network, importTime, err := loadMap(*mapPath)
	if err != nil {
		return err
	}
	source, err := resolve(network, fromSpec)
	if err != nil {
		return fmt.Errorf("-from: %w", err)
	}
	target, err := resolve(network, toSpec)
	if err != nil {
		return fmt.Errorf("-to: %w", err)
	}

	start := time.Now()
	result, err := run(network, source.Node, target.Node)
	if err != nil {
		return err
	}
	output := routeOutput{
		Map: *mapPath, Algorithm: *algorithm, From: source, To: target, Status: "found",
		Distance: result.Distance, Path: result.Path, Expanded: result.Expanded,
		ImportMs: ms(importTime), ComputeMs: ms(time.Since(start)),
	}
	if !result.Found {
		output.Status = "unreachable"
	}

	if *asJSON {
		if err := writeJSON(out, output); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "Algorithm : %s\n", output.Algorithm)
		fmt.Fprintf(out, "From      : %s\n", describePoint(source))
		fmt.Fprintf(out, "To        : %s\n", describePoint(target))
		fmt.Fprintf(out, "Status    : %s\n", output.Status)
		if result.Found {
			fmt.Fprintf(out, "Distance  : %.1f m\n", output.Distance)
			fmt.Fprintf(out, "Path      : %s\n", formatPath(output.Path, *fullPath))
		}
		fmt.Fprintf(out, "Explored  : %d nodes\n", output.Expanded)
		fmt.Fprintf(out, "Time      : %.3f ms (map import %.0f ms)\n", output.ComputeMs, output.ImportMs)
	}
	if !result.Found {
		return fmt.Errorf("%w: no path from node %d to node %d", errUnreachable, source.Node, target.Node)
	}
	return nil
}
