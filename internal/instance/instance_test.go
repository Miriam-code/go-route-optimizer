package instance

import (
	"bytes"
	"reflect"
	"testing"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/osm"
	"go-route-optimizer/internal/vrp"
)

func gridGraph(t *testing.T, rows, cols int, oneWayRatio float64) *graph.Graph {
	var buffer bytes.Buffer
	WriteGridOSM(&buffer, rows, cols, oneWayRatio, 1)
	network, err := osm.Load(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	return network
}

func TestGridIsLoadable(t *testing.T) {
	network := gridGraph(t, 4, 5, 0)
	if len(network.NodeIDs()) != 20 {
		t.Fatalf("expected 20 nodes, got %d", len(network.NodeIDs()))
	}
}

func TestGenerate(t *testing.T) {
	network := gridGraph(t, 10, 10, 0.3)
	options := Options{Seed: 42, Customers: 20, MinDemand: 2, MaxDemand: 8, Vehicles: 4}
	first, err := Generate(network, options)
	if err != nil {
		t.Fatal(err)
	}

	// Même graine = même instance.
	second, _ := Generate(network, options)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same seed must give the same instance")
	}

	if len(first.Customers) != 20 {
		t.Fatalf("expected 20 customers, got %d", len(first.Customers))
	}
	for _, c := range first.Customers {
		if c.Node == first.Depot || c.Demand < 2 || c.Demand > 8 {
			t.Fatalf("bad customer %+v", c)
		}
	}

	// L'instance doit pouvoir être résolue.
	matrix, err := distance.Compute(network, first.NodeIDs())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vrp.ClarkeWright(matrix, first.Problem()); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateTooManyCustomers(t *testing.T) {
	network := gridGraph(t, 3, 3, 0)
	if _, err := Generate(network, Options{Customers: 9, MinDemand: 1, MaxDemand: 1, Vehicles: 1}); err == nil {
		t.Fatal("9 nodes cannot hold a depot and 9 customers")
	}
}

// Vérifie que les fichiers de data/instances sont valides.
func TestDataInstances(t *testing.T) {
	for _, name := range []string{"demo", "grid-small", "grid-medium", "grid-tight"} {
		in, err := ReadFile("../../data/instances/" + name + ".json")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		network, err := osm.LoadFile("../../" + in.Map)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		matrix, err := distance.Compute(network, in.NodeIDs())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := vrp.ClarkeWright(matrix, in.Problem()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
