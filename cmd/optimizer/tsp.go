package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/evaluation"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/instance"
	"go-route-optimizer/internal/tsp"
)

// tripInput regroupe les options communes à tsp et vrp : carte, dépôt et
// clients, donnés soit directement, soit par un fichier d'instance JSON
// (cmd/gen-instances). Les options explicites l'emportent sur l'instance.
type tripInput struct {
	mapPath, depot, stops, instancePath string
}

func (t *tripInput) register(flags *flag.FlagSet, stopsName, stopsHelp string) {
	flags.StringVar(&t.mapPath, "map", "", "OSM XML map (default: the map of -instance)")
	flags.StringVar(&t.depot, "depot", "", "depot: node id or lat,lon")
	flags.StringVar(&t.stops, stopsName, "", stopsHelp)
	flags.StringVar(&t.instancePath, "instance", "", "instance JSON file (cmd/gen-instances) providing map, depot and customers")
}

// load lit l'instance éventuelle et complète les options manquantes.
func (t *tripInput) load() (*instance.Instance, error) {
	if t.instancePath == "" {
		if t.depot == "" || t.stops == "" {
			return nil, errors.New("give -depot and the delivery points, or -instance")
		}
		return nil, nil
	}
	in, err := instance.ReadFile(t.instancePath)
	if err != nil {
		return nil, fmt.Errorf("-instance: %w", err)
	}
	if t.mapPath == "" {
		t.mapPath = in.Map
	}
	if t.depot == "" {
		t.depot = strconv.FormatInt(int64(in.Depot), 10)
	}
	return &in, nil
}

type tspOutput struct {
	Map             string          `json:"map"`
	Depot           resolvedPoint   `json:"depot"`
	Clients         []resolvedPoint `json:"clients"`
	Algorithm       string          `json:"algorithm"`
	Improve         string          `json:"improve"`
	Status          string          `json:"status"` // valid | no-tour
	Order           []graph.NodeID  `json:"order"`
	DistanceBefore  float64         `json:"distance_before_m"`
	Distance        float64         `json:"distance_m"`
	ImportMs        float64         `json:"import_ms"`
	MatrixMs        float64         `json:"matrix_ms"`
	ConstructionMs  float64         `json:"construction_ms"`
	ImprovementMs   float64         `json:"improvement_ms"`
	UnreachablePair int             `json:"unreachable_pairs"`
}

var improvements = map[string][]func(*distance.Matrix, tsp.Tour) (tsp.Tour, error){
	"none":         nil,
	"2-opt":        {tsp.TwoOpt},
	"or-opt":       {tsp.OrOpt},
	"2-opt+or-opt": {tsp.TwoOpt, tsp.OrOpt},
}

func runTSP(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("tsp", flag.ContinueOnError)
	var input tripInput
	input.register(flags, "stops", `delivery points: "id,id,..." or "lat,lon; lat,lon; ..."`)
	algorithm := flags.String("algorithm", "nearest-neighbor", fmt.Sprintf("nearest-neighbor or exact (Held-Karp, <= %d clients)", evaluation.MaxExactClients))
	improve := flags.String("improve", "none", "none, 2-opt, or-opt or 2-opt+or-opt")
	asJSON := flags.Bool("json", false, "print the result as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}

	construct := map[string]func(*distance.Matrix, graph.NodeID) (tsp.Tour, error){
		"nearest-neighbor": tsp.NearestNeighbor,
		"exact":            evaluation.ExactTSP,
	}[*algorithm]
	if construct == nil {
		return fmt.Errorf("-algorithm must be nearest-neighbor or exact, got %q", *algorithm)
	}
	steps, ok := improvements[*improve]
	if !ok {
		return fmt.Errorf("-improve must be none, 2-opt, or-opt or 2-opt+or-opt, got %q", *improve)
	}
	in, err := input.load()
	if err != nil {
		return err
	}
	var clientSpecs []pointSpec
	if input.stops != "" {
		if clientSpecs, err = parsePointList(input.stops); err != nil {
			return fmt.Errorf("-stops: %w", err)
		}
	} else {
		for _, c := range in.Customers {
			clientSpecs = append(clientSpecs, pointSpec{raw: strconv.FormatInt(int64(c.Node), 10), node: c.Node})
		}
	}
	if len(clientSpecs) == 0 {
		return errors.New("at least one delivery point is required")
	}
	depotSpec, err := parsePoint(input.depot)
	if err != nil {
		return fmt.Errorf("-depot: %w", err)
	}

	network, importTime, err := loadMap(input.mapPath)
	if err != nil {
		return err
	}
	depot, clients, err := resolveDistinct(network, depotSpec, clientSpecs)
	if err != nil {
		return err
	}
	nodes := []graph.NodeID{depot.Node}
	for _, c := range clients {
		nodes = append(nodes, c.Node)
	}

	start := time.Now()
	matrix, err := distance.Compute(network, nodes)
	if err != nil {
		return err
	}
	output := tspOutput{
		Map: input.mapPath, Depot: depot, Clients: clients, Algorithm: *algorithm, Improve: *improve,
		ImportMs: ms(importTime), MatrixMs: ms(time.Since(start)), UnreachablePair: countUnreachable(matrix),
	}

	start = time.Now()
	tour, err := construct(matrix, depot.Node)
	output.ConstructionMs = ms(time.Since(start))
	if errors.Is(err, tsp.ErrNoTour) {
		output.Status = "no-tour"
		if err := printTSP(out, output, *asJSON); err != nil {
			return err
		}
		return fmt.Errorf("%w: some delivery points cannot be reached or left (one-way streets, disconnected roads)", errUnreachable)
	}
	if err != nil {
		return err
	}
	output.DistanceBefore = tour.Distance

	start = time.Now()
	for _, step := range steps {
		if tour, err = step(matrix, tour); err != nil {
			return err
		}
	}
	output.ImprovementMs = ms(time.Since(start))
	if err := evaluation.CheckTour(matrix, depot.Node, tour); err != nil {
		return fmt.Errorf("internal error, invalid tour: %w", err)
	}
	output.Status, output.Order, output.Distance = "valid", tour.Order, tour.Distance
	return printTSP(out, output, *asJSON)
}

func printTSP(out io.Writer, o tspOutput, asJSON bool) error {
	if asJSON {
		return writeJSON(out, o)
	}
	fmt.Fprintf(out, "Depot        : %s\n", describePoint(o.Depot))
	for _, c := range o.Clients {
		if c.Coordinates {
			fmt.Fprintf(out, "Client       : %s\n", describePoint(c))
		}
	}
	fmt.Fprintf(out, "Clients      : %d\n", len(o.Clients))
	fmt.Fprintf(out, "Status       : %s\n", o.Status)
	if o.Status != "valid" {
		fmt.Fprintf(out, "Unreachable  : %d directed pairs in the distance matrix\n", o.UnreachablePair)
		return nil
	}
	fmt.Fprintf(out, "Construction : %-17s %.1f m\n", o.Algorithm, o.DistanceBefore)
	if o.Improve != "none" {
		gain := 0.0
		if o.DistanceBefore > 0 {
			gain = (o.DistanceBefore - o.Distance) / o.DistanceBefore * 100
		}
		fmt.Fprintf(out, "Improvement  : %-17s %.1f m (-%.1f %%)\n", o.Improve, o.Distance, gain)
	}
	fmt.Fprintf(out, "Order        : %s\n", formatPath(o.Order, true))
	fmt.Fprintf(out, "Time         : matrix %.1f ms, construction %.3f ms, improvement %.3f ms (map import %.0f ms)\n",
		o.MatrixMs, o.ConstructionMs, o.ImprovementMs, o.ImportMs)
	return nil
}

func countUnreachable(matrix *distance.Matrix) int {
	count := 0
	for _, from := range matrix.NodeIDs() {
		for _, to := range matrix.NodeIDs() {
			if _, ok := matrix.Distance(from, to); !ok {
				count++
			}
		}
	}
	return count
}
