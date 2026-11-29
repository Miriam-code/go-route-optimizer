package shortestpath

import (
	"math"
	"reflect"
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestDijkstraToFindsCheapestPath(t *testing.T) {
	network := graph.New()
	for _, id := range []graph.NodeID{1, 2, 3} {
		network.AddNode(graph.Node{ID: id})
	}
	network.AddEdge(1, 2, 2)
	network.AddEdge(2, 3, 3)
	network.AddEdge(1, 3, 10)

	result, err := DijkstraTo(network, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Distance != 5 || !reflect.DeepEqual(result.Path, []graph.NodeID{1, 2, 3}) {
		t.Fatalf("got %+v", result)
	}
	if result.Expanded != 3 {
		t.Fatalf("expected 3 expanded nodes, got %d", result.Expanded)
	}
}

func TestDijkstraToUnreachableAndOneWay(t *testing.T) {
	network := graph.New()
	network.AddNode(graph.Node{ID: 1})
	network.AddNode(graph.Node{ID: 2})
	network.AddEdge(1, 2, 1) // sens unique 1 -> 2

	result, err := DijkstraTo(network, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if result.Found {
		t.Fatalf("2 -> 1 must be unreachable, got %+v", result)
	}
	if _, err := DijkstraTo(network, 1, 99); err == nil {
		t.Fatal("expected an error for an unknown target")
	}
}

// DijkstraTo, Dijkstra (arbre complet) et AStar doivent donner les mêmes
// distances, et A* ne doit jamais explorer plus de nœuds que Dijkstra.
func TestDijkstraToMatchesTreeAndAStar(t *testing.T) {
	network := geoGrid(t, 15)
	for _, pair := range [][2]graph.NodeID{{1, 225}, {8, 120}, {200, 3}, {113, 113}} {
		tree, _ := Dijkstra(network, pair[0])
		_, want, reachable := tree.PathTo(pair[1])

		got, err := DijkstraTo(network, pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		astar, err := AStar(network, pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if got.Found != reachable || astar.Found != reachable {
			t.Fatalf("pair %v: reachability mismatch", pair)
		}
		if math.Abs(got.Distance-want) > 1e-6 || math.Abs(astar.Distance-want) > 1e-6 {
			t.Fatalf("pair %v: dijkstraTo=%v astar=%v tree=%v", pair, got.Distance, astar.Distance, want)
		}
		if astar.Expanded > got.Expanded {
			t.Fatalf("pair %v: A* expanded %d > Dijkstra %d", pair, astar.Expanded, got.Expanded)
		}
	}
}
