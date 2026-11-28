package shortestpath

import (
	"math"
	"math/rand"
	"reflect"
	"testing"

	"go-route-optimizer/internal/graph"
)

// geoGrid crée une grille de nœuds GPS reliés par des routes un peu plus
// longues que la ligne droite, avec quelques sens uniques.
func geoGrid(t testing.TB, size int) *graph.Graph {
	random := rand.New(rand.NewSource(1))
	network := graph.New()
	id := func(row, col int) graph.NodeID { return graph.NodeID(row*size + col + 1) }
	for row := 0; row < size; row++ {
		for col := 0; col < size; col++ {
			network.AddNode(graph.Node{ID: id(row, col), Latitude: 48.85 + float64(row)*0.0009, Longitude: 2.35 + float64(col)*0.00137})
		}
	}
	connect := func(a, b graph.NodeID) {
		from, _ := network.Node(a)
		to, _ := network.Node(b)
		weight := HaversineMeters(from, to) * (1 + random.Float64())
		network.AddEdge(a, b, weight)
		if random.Float64() < 0.85 {
			network.AddEdge(b, a, weight)
		}
	}
	for row := 0; row < size; row++ {
		for col := 0; col < size; col++ {
			if col+1 < size {
				connect(id(row, col), id(row, col+1))
			}
			if row+1 < size {
				connect(id(row, col), id(row+1, col))
			}
		}
	}
	return network
}

func TestAStarFindsCheapestPath(t *testing.T) {
	network := graph.New()
	for _, id := range []graph.NodeID{1, 2, 3, 4} {
		network.AddNode(graph.Node{ID: id})
	}
	network.AddEdge(1, 2, 2)
	network.AddEdge(2, 3, 3)
	network.AddEdge(1, 3, 10)

	result, err := AStar(network, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Distance != 5 || !reflect.DeepEqual(result.Path, []graph.NodeID{1, 2, 3}) {
		t.Fatalf("got %+v", result)
	}

	result, _ = AStar(network, 1, 4)
	if result.Found {
		t.Fatal("node 4 should be unreachable")
	}

	if _, err := AStar(network, 1, 99); err == nil {
		t.Fatal("expected error for unknown target")
	}
}

func TestAStarMatchesDijkstra(t *testing.T) {
	network := geoGrid(t, 15)
	random := rand.New(rand.NewSource(7))
	ids := network.NodeIDs()
	for i := 0; i < 100; i++ {
		source := ids[random.Intn(len(ids))]
		target := ids[random.Intn(len(ids))]

		tree, _ := Dijkstra(network, source)
		expected, reachable := tree.Distances[target]
		result, err := AStar(network, source, target)
		if err != nil {
			t.Fatal(err)
		}
		if result.Found != reachable || (reachable && math.Abs(result.Distance-expected) > 1e-6) {
			t.Fatalf("%d->%d: A* %v, Dijkstra %v", source, target, result.Distance, expected)
		}
	}
}

func TestAStarExploresLessThanDijkstra(t *testing.T) {
	network := geoGrid(t, 30)
	result, _ := AStar(network, 1, 450)
	tree, _ := Dijkstra(network, 1)
	if result.Expanded >= len(tree.Distances) {
		t.Fatalf("A* explored %d nodes, Dijkstra %d", result.Expanded, len(tree.Distances))
	}
}

func BenchmarkDijkstra(b *testing.B) {
	network := geoGrid(b, 60)
	for i := 0; i < b.N; i++ {
		tree, _ := Dijkstra(network, 1)
		tree.PathTo(1830)
	}
}

func BenchmarkAStar(b *testing.B) {
	network := geoGrid(b, 60)
	for i := 0; i < b.N; i++ {
		AStar(network, 1, 1830)
	}
}
