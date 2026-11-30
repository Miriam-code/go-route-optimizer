// optimizer est l'interface en ligne de commande du projet (spec §7).
//
//	go run ./cmd/optimizer route -map data/paris-medium.osm -from 48.8311,2.3557 -to 48.8337,2.3765
//	go run ./cmd/optimizer tsp -instance data/instances/grid-small.json -improve 2-opt+or-opt
//	go run ./cmd/optimizer vrp -instance data/instances/grid-medium.json -improve local-search
//	go run ./cmd/optimizer benchmark -maps data/paris-small.osm,data/paris-medium.osm -out results
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = `usage: optimizer <command> [options]

commands:
  route       shortest path between two points (Dijkstra or A*)
  tsp         single-vehicle tour (nearest neighbor or exact, optional 2-opt / Or-opt)
  vrp         capacitated multi-vehicle routes (Clarke & Wright, optional local search)
  benchmark   compare Dijkstra/A*, TSP heuristics and VRP, export CSV

Points are OSM node ids or "lat,lon" coordinates snapped to the nearest road node.
Exit status: 0 success, 1 error, 2 valid input but no path / tour / feasible solution.
Run "optimizer <command> -h" for the options of a command.`

var commands = map[string]func([]string, io.Writer) error{
	"route":     runRoute,
	"tsp":       runTSP,
	"vrp":       runVRP,
	"benchmark": func(args []string, out io.Writer) error { return runBenchmark(args) },
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 1
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(stdout, usage)
		return 0
	}
	command, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "unknown command %q\n\n%s\n", args[0], usage)
		return 1
	}
	err := command(args[1:], stdout)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errUnreachable):
		fmt.Fprintln(stderr, err)
		return 2
	default:
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
}
