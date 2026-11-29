// optimizer est l'interface en ligne de commande du projet (spec §7).
//
//	go run ./cmd/optimizer benchmark -maps data/grid-10x10.osm,data/grid-25x25.osm -out results
package main

import (
	"fmt"
	"os"
)

const usage = `usage: optimizer <command> [options]

commands:
  benchmark   compare Dijkstra/A*, TSP heuristics and VRP, export CSV

Run "optimizer <command> -h" for the options of a command.`

func main() {
	if len(os.Args) < 2 {
		fail(usage)
	}
	var err error
	switch os.Args[1] {
	case "benchmark":
		err = runBenchmark(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Println(usage)
		return
	default:
		fail(fmt.Sprintf("unknown command %q\n\n%s", os.Args[1], usage))
	}
	if err != nil {
		fail("error: " + err.Error())
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
