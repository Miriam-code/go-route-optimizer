// Commande gen-instances : génère des réseaux en damier et des jeux de test
// (dépôt, points de livraison, demandes) reproductibles.
//
//	go run ./cmd/gen-instances grid -rows 20 -cols 20 -oneway 0.2 -out data/grid-20x20.osm
//	go run ./cmd/gen-instances instance -map data/grid-20x20.osm -customers 30 -seed 1 -out data/instances/x.json
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/instance"
	"go-route-optimizer/internal/osm"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gen-instances:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: gen-instances grid|instance [flags]")
	}
	switch args[0] {
	case "grid":
		return runGrid(args[1:], stdout)
	case "instance":
		return runInstance(args[1:], stdout)
	default:
		return fmt.Errorf("unknown command %q (expected grid or instance)", args[0])
	}
}

func runGrid(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("grid", flag.ContinueOnError)
	options := instance.GridOptions{}
	flags.IntVar(&options.Rows, "rows", 10, "number of rows")
	flags.IntVar(&options.Cols, "cols", 10, "number of columns")
	flags.Float64Var(&options.SpacingMeters, "spacing", 100, "distance between intersections in meters")
	flags.Float64Var(&options.OneWayRatio, "oneway", 0, "share of one-way streets (0-1)")
	flags.Float64Var(&options.Jitter, "jitter", 0, "random node displacement, fraction of spacing")
	flags.Int64Var(&options.Seed, "seed", 1, "random seed")
	out := flags.String("out", "", "output .osm file (default stdout)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	return withOutput(*out, stdout, func(writer io.Writer) error {
		return instance.WriteGridOSM(writer, options)
	})
}

func runInstance(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("instance", flag.ContinueOnError)
	options := instance.Options{}
	mapPath := flags.String("map", "", "OSM XML map (required)")
	depot := flags.Int64("depot", 0, "depot OSM node id (default: node closest to the center)")
	flags.StringVar(&options.Name, "name", "", "instance name")
	flags.IntVar(&options.Customers, "customers", 10, "number of delivery points")
	flags.IntVar(&options.MinDemand, "min-demand", 1, "minimum demand per customer")
	flags.IntVar(&options.MaxDemand, "max-demand", 10, "maximum demand per customer")
	flags.IntVar(&options.Vehicles, "vehicles", 3, "number of vehicles")
	flags.IntVar(&options.Capacity, "capacity", 0, "vehicle capacity (0: automatic, ~25% slack)")
	flags.Int64Var(&options.Seed, "seed", 1, "random seed")
	out := flags.String("out", "", "output .json file (default stdout)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *mapPath == "" {
		return fmt.Errorf("-map is required")
	}
	options.Map = *mapPath
	options.Depot = graph.NodeID(*depot)

	network, err := osm.LoadFile(*mapPath)
	if err != nil {
		return err
	}
	generated, err := instance.Generate(network, options)
	if err != nil {
		return err
	}
	return withOutput(*out, stdout, generated.Write)
}

func withOutput(path string, stdout io.Writer, write func(io.Writer) error) error {
	if path == "" {
		return write(stdout)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(file); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
