package shortestpath

import (
	"reflect"
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestDijkstraFindsCheapestPath(t *testing.T) {
	network := graph.New()
	for _, id := range []graph.NodeID{1, 2, 3, 4} {
		if err := network.AddNode(graph.Node{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []struct {
		from, to graph.NodeID
		weight   float64
	}{{1, 2, 2}, {2, 3, 3}, {1, 3, 10}, {3, 1, 1}} {
		if err := network.AddEdge(edge.from, edge.to, edge.weight); err != nil {
			t.Fatal(err)
		}
	}

	tree, err := Dijkstra(network, 1)
	if err != nil {
		t.Fatal(err)
	}
	path, distance, reachable := tree.PathTo(3)
	if !reachable || distance != 5 || !reflect.DeepEqual(path, []graph.NodeID{1, 2, 3}) {
		t.Fatalf("got path %v with distance %v (reachable=%v)", path, distance, reachable)
	}
	if _, _, reachable := tree.PathTo(4); reachable {
		t.Fatal("expected node 4 to be unreachable")
	}
}
