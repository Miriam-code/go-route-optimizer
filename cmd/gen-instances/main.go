// gen-instances génère des cartes en quadrillage et des jeux de test.
//
//	go run ./cmd/gen-instances grid -rows 10 -cols 10 -out data/grid-10x10.osm
//	go run ./cmd/gen-instances instance -map data/grid-10x10.osm -customers 12 -out data/instances/grid-small.json
package main

import (
	"flag"
	"fmt"
	"os"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/instance"
	"go-route-optimizer/internal/osm"
)

func main() {
	if len(os.Args) < 2 {
		fail("usage: gen-instances grid|instance [options]")
	}
	switch os.Args[1] {
	case "grid":
		grid(os.Args[2:])
	case "instance":
		generate(os.Args[2:])
	default:
		fail("unknown command " + os.Args[1])
	}
}

func grid(args []string) {
	flags := flag.NewFlagSet("grid", flag.ExitOnError)
	rows := flags.Int("rows", 10, "number of rows")
	cols := flags.Int("cols", 10, "number of columns")
	oneWay := flags.Float64("oneway", 0, "share of one-way streets (0-1)")
	seed := flags.Int64("seed", 1, "random seed")
	out := flags.String("out", "grid.osm", "output file")
	flags.Parse(args)

	file, err := os.Create(*out)
	if err != nil {
		fail(err.Error())
	}
	defer file.Close()
	if err := instance.WriteGridOSM(file, *rows, *cols, *oneWay, *seed); err != nil {
		fail(err.Error())
	}
}

func generate(args []string) {
	flags := flag.NewFlagSet("instance", flag.ExitOnError)
	options := instance.Options{}
	mapPath := flags.String("map", "", "OSM map (required)")
	depot := flags.Int64("depot", 0, "depot node (0 = center of the map)")
	flags.IntVar(&options.Customers, "customers", 10, "number of customers")
	flags.IntVar(&options.MinDemand, "min-demand", 1, "minimum demand")
	flags.IntVar(&options.MaxDemand, "max-demand", 10, "maximum demand")
	flags.IntVar(&options.Vehicles, "vehicles", 3, "number of vehicles")
	flags.IntVar(&options.Capacity, "capacity", 0, "vehicle capacity (0 = automatic)")
	flags.Int64Var(&options.Seed, "seed", 1, "random seed")
	out := flags.String("out", "instance.json", "output file")
	flags.Parse(args)

	network, err := osm.LoadFile(*mapPath)
	if err != nil {
		fail(err.Error())
	}
	options.Map = *mapPath
	options.Depot = graph.NodeID(*depot)
	result, err := instance.Generate(network, options)
	if err != nil {
		fail(err.Error())
	}

	file, err := os.Create(*out)
	if err != nil {
		fail(err.Error())
	}
	defer file.Close()
	result.Write(file)
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
