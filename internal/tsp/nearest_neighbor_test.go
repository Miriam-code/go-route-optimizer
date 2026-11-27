package tsp

import (
	"reflect"
	"testing"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

func TestNearestNeighborBuildsClosedTour(t *testing.T) {
	network := graph.New()
	for _, id := range []graph.NodeID{1, 2, 3} {
		_ = network.AddNode(graph.Node{ID: id})
	}
	for _, edge := range []struct {
		from, to graph.NodeID
		weight   float64
	}{{1, 2, 1}, {1, 3, 3}, {2, 3, 1}, {2, 1, 5}, {3, 1, 1}, {3, 2, 1}} {
		_ = network.AddEdge(edge.from, edge.to, edge.weight)
	}
	matrix, err := distance.Compute(network, []graph.NodeID{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}

	tour, err := NearestNeighbor(matrix, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tour.Order, []graph.NodeID{1, 2, 3, 1}) || tour.Distance != 3 {
		t.Fatalf("unexpected tour: %+v", tour)
	}
}

func TestNearestNeighborReportsMissingReturnPath(t *testing.T) {
	network := graph.New()
	_ = network.AddNode(graph.Node{ID: 1})
	_ = network.AddNode(graph.Node{ID: 2})
	_ = network.AddEdge(1, 2, 1)
	matrix, err := distance.Compute(network, []graph.NodeID{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NearestNeighbor(matrix, 1); err != ErrNoTour {
		t.Fatalf("expected no-tour error, got %v", err)
	}
}
