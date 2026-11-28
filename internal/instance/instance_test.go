package instance

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/osm"
	"go-route-optimizer/internal/shortestpath"
	"go-route-optimizer/internal/tsp"
	"go-route-optimizer/internal/vrp"
)

func gridGraph(t *testing.T, options GridOptions) *graph.Graph {
	t.Helper()
	var buffer bytes.Buffer
	if err := WriteGridOSM(&buffer, options); err != nil {
		t.Fatal(err)
	}
	network, err := osm.Load(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	return network
}

func TestGridOSMIsLoadable(t *testing.T) {
	network := gridGraph(t, GridOptions{Rows: 4, Cols: 5, Seed: 1})
	if got := len(network.NodeIDs()); got != 20 {
		t.Fatalf("expected 20 nodes, got %d", got)
	}
	// Coin à coin : 3 + 4 segments de 100 m, à vol d'oiseau ~500 m.
	result, err := shortestpath.AStar(network, 1, 20)
	if err != nil || !result.Found {
		t.Fatalf("A* failed: %+v (%v)", result, err)
	}
	if result.Distance < 690 || result.Distance > 710 {
		t.Fatalf("expected ~700 m, got %v", result.Distance)
	}
}

func TestGenerateIsReproducibleAndValid(t *testing.T) {
	network := gridGraph(t, GridOptions{Rows: 10, Cols: 10, OneWayRatio: 0.3, Jitter: 0.3, Seed: 5})
	options := Options{Seed: 42, Customers: 20, MinDemand: 2, MaxDemand: 8, Vehicles: 4}
	first, err := Generate(network, options)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(network, options)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same seed must give the same instance")
	}
	other, err := Generate(network, Options{Seed: 43, Customers: 20, MinDemand: 2, MaxDemand: 8, Vehicles: 4})
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(first.Customers, other.Customers) {
		t.Fatal("different seeds should give different instances")
	}

	if len(first.Customers) != 20 || first.Capacity <= 0 {
		t.Fatalf("unexpected instance %+v", first)
	}
	seen := map[graph.NodeID]bool{first.Depot: true}
	total := 0
	for _, customer := range first.Customers {
		if seen[customer.Node] {
			t.Fatalf("duplicate or depot node %d", customer.Node)
		}
		seen[customer.Node] = true
		if customer.Demand < 2 || customer.Demand > 8 {
			t.Fatalf("demand out of range: %+v", customer)
		}
		total += customer.Demand
	}
	if first.Capacity*first.Vehicles < total {
		t.Fatalf("auto capacity %d too small for total demand %d", first.Capacity, total)
	}

	// Le jeu de test doit être exploitable de bout en bout.
	matrix, err := distance.Compute(network, first.NodeIDs())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tsp.NearestNeighbor(matrix, first.Depot); err != nil {
		t.Fatalf("TSP on generated instance: %v", err)
	}
	solution, err := vrp.ClarkeWright(matrix, first.Problem())
	if err != nil && !errors.Is(err, vrp.ErrTooManyRoutes) {
		t.Fatalf("VRP on generated instance: %v", err)
	}
	if solution.VehiclesUsed == 0 {
		t.Fatal("expected at least one route")
	}
}

func TestGenerateRejectsTooManyCustomers(t *testing.T) {
	network := gridGraph(t, GridOptions{Rows: 3, Cols: 3})
	if _, err := Generate(network, Options{Customers: 9}); !errors.Is(err, ErrNotEnoughNodes) {
		t.Fatalf("expected ErrNotEnoughNodes, got %v", err)
	}
	if _, err := Generate(network, Options{Customers: 8}); err != nil {
		t.Fatalf("8 customers + depot should fit in 9 nodes: %v", err)
	}
	if _, err := Generate(network, Options{Customers: 2, Depot: 999}); err == nil {
		t.Fatal("expected error for unknown depot")
	}
}

func TestInstanceJSONRoundTrip(t *testing.T) {
	original := Instance{Name: "demo", Map: "web/demo.osm", Seed: 1, Depot: 101,
		Customers: []Customer{{102, 3}, {103, 4}}, Vehicles: 2, Capacity: 5}
	var buffer bytes.Buffer
	if err := original.Write(&buffer); err != nil {
		t.Fatal(err)
	}
	decoded, err := Read(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Fatalf("got %+v", decoded)
	}
}

func TestCommittedInstancesMatchTheirMaps(t *testing.T) {
	paths := []string{
		"../../data/instances/demo.json",
		"../../data/instances/grid-small.json",
		"../../data/instances/grid-medium.json",
		"../../data/instances/grid-tight.json",
	}
	for _, path := range paths {
		loaded, err := ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		network, err := osm.LoadFile("../../" + loaded.Map)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		matrix, err := distance.Compute(network, loaded.NodeIDs())
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if _, err := vrp.ClarkeWright(matrix, loaded.Problem()); err != nil {
			t.Fatalf("%s: VRP failed: %v", path, err)
		}
	}
}
