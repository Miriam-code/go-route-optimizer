package distance

import (
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestComputeRejectsNilGraph(t *testing.T) {
	if _, err := Compute(nil, []graph.NodeID{1}); err == nil {
		t.Fatal("expected an error for a nil graph")
	}
}

func TestComputePreservesDirectedAndUnreachableDistances(t *testing.T) {
	network := graph.New()
	for _, id := range []graph.NodeID{1, 2, 3} {
		_ = network.AddNode(graph.Node{ID: id})
	}
	_ = network.AddEdge(1, 2, 4)
	_ = network.AddEdge(2, 3, 6)

	matrix, err := Compute(network, []graph.NodeID{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if value, reachable := matrix.Distance(1, 3); !reachable || value != 10 {
		t.Fatalf("expected distance 1->3 of 10, got %v (reachable=%v)", value, reachable)
	}
	if _, reachable := matrix.Distance(3, 1); reachable {
		t.Fatal("expected 3->1 to be unreachable")
	}
	if value, reachable := matrix.Distance(2, 2); !reachable || value != 0 {
		t.Fatalf("expected zero diagonal, got %v (reachable=%v)", value, reachable)
	}
}
