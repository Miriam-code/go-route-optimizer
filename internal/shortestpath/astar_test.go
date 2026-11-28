package shortestpath

import (
	"math"
	"math/rand"
	"reflect"
	"testing"

	"go-route-optimizer/internal/graph"
)

// geoGrid construit une grille rows x cols de nœuds espacés d'environ 100 m,
// avec des arêtes bidirectionnelles pondérées par la distance haversine
// multipliée par un facteur >= 1 (routes « sinueuses »), ce qui garde
// l'heuristique à vol d'oiseau admissible.
func geoGrid(t testing.TB, rows, cols int, seed int64) *graph.Graph {
	t.Helper()
	random := rand.New(rand.NewSource(seed))
	network := graph.New()
	id := func(row, col int) graph.NodeID { return graph.NodeID(row*cols + col + 1) }
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			node := graph.Node{ID: id(row, col), Latitude: 48.85 + float64(row)*0.0009, Longitude: 2.35 + float64(col)*0.00137}
			if err := network.AddNode(node); err != nil {
				t.Fatal(err)
			}
		}
	}
	connect := func(a, b graph.NodeID) {
		from, _ := network.Node(a)
		to, _ := network.Node(b)
		weight := HaversineMeters(from, to) * (1 + random.Float64())
		if err := network.AddEdge(a, b, weight); err != nil {
			t.Fatal(err)
		}
		if random.Float64() < 0.85 { // quelques sens uniques
			if err := network.AddEdge(b, a, weight); err != nil {
				t.Fatal(err)
			}
		}
	}
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			if col+1 < cols {
				connect(id(row, col), id(row, col+1))
			}
			if row+1 < rows {
				connect(id(row, col), id(row+1, col))
			}
		}
	}
	return network
}

func TestAStarFindsCheapestPath(t *testing.T) {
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

	result, err := AStar(network, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Distance != 5 || !reflect.DeepEqual(result.Path, []graph.NodeID{1, 2, 3}) {
		t.Fatalf("got %+v", result)
	}

	unreachable, err := AStar(network, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if unreachable.Found || unreachable.Path != nil {
		t.Fatalf("expected node 4 to be unreachable, got %+v", unreachable)
	}
}

func TestAStarSourceEqualsTarget(t *testing.T) {
	network := graph.New()
	if err := network.AddNode(graph.Node{ID: 7}); err != nil {
		t.Fatal(err)
	}
	result, err := AStar(network, 7, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Distance != 0 || !reflect.DeepEqual(result.Path, []graph.NodeID{7}) {
		t.Fatalf("got %+v", result)
	}
}

func TestAStarRejectsUnknownNodes(t *testing.T) {
	network := graph.New()
	if err := network.AddNode(graph.Node{ID: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := AStar(network, 99, 1); err == nil {
		t.Fatal("expected error for unknown source")
	}
	if _, err := AStar(network, 1, 99); err == nil {
		t.Fatal("expected error for unknown target")
	}
	if _, err := AStar(nil, 1, 1); err == nil {
		t.Fatal("expected error for nil graph")
	}
}

func TestAStarMatchesDijkstraOnGeoGrid(t *testing.T) {
	network := geoGrid(t, 15, 15, 42)
	random := rand.New(rand.NewSource(7))
	ids := network.NodeIDs()
	for query := 0; query < 100; query++ {
		source := ids[random.Intn(len(ids))]
		target := ids[random.Intn(len(ids))]
		tree, err := Dijkstra(network, source)
		if err != nil {
			t.Fatal(err)
		}
		expected, reachable := tree.Distances[target]

		result, err := AStar(network, source, target)
		if err != nil {
			t.Fatal(err)
		}
		if result.Found != reachable {
			t.Fatalf("%d->%d: A* found=%v, Dijkstra reachable=%v", source, target, result.Found, reachable)
		}
		if !reachable {
			continue
		}
		if math.Abs(result.Distance-expected) > 1e-6 {
			t.Fatalf("%d->%d: A* %v, Dijkstra %v", source, target, result.Distance, expected)
		}
		if pathCost(t, network, result.Path) != result.Distance {
			t.Fatalf("%d->%d: path cost does not match reported distance", source, target)
		}
	}
}

func TestAStarExpandsFewerNodesThanBlindSearch(t *testing.T) {
	network := geoGrid(t, 30, 30, 1)
	source, target := graph.NodeID(1), graph.NodeID(30*30)
	informed, err := AStar(network, source, target)
	if err != nil {
		t.Fatal(err)
	}
	blind, err := AStarWithHeuristic(network, source, target, ZeroHeuristic)
	if err != nil {
		t.Fatal(err)
	}
	if !informed.Found || !blind.Found || math.Abs(informed.Distance-blind.Distance) > 1e-6 {
		t.Fatalf("informed %+v, blind %+v", informed.Distance, blind.Distance)
	}
	if informed.Expanded >= blind.Expanded {
		t.Fatalf("expected A* to expand fewer nodes: %d vs %d", informed.Expanded, blind.Expanded)
	}
}

func pathCost(t *testing.T, network *graph.Graph, path []graph.NodeID) float64 {
	t.Helper()
	total := 0.0
	for index := 0; index+1 < len(path); index++ {
		edges, _ := network.Neighbors(path[index])
		best := math.Inf(1)
		for _, edge := range edges {
			if edge.To == path[index+1] && edge.Weight < best {
				best = edge.Weight
			}
		}
		if math.IsInf(best, 1) {
			t.Fatalf("no edge %d->%d in path", path[index], path[index+1])
		}
		total += best
	}
	return total
}

// benchmarkQueries renvoie des paires (source, cible) aléatoires mais
// reproductibles, partagées par les deux benchmarks pour une comparaison juste.
func benchmarkQueries(network *graph.Graph, count int) [][2]graph.NodeID {
	random := rand.New(rand.NewSource(11))
	ids := network.NodeIDs()
	queries := make([][2]graph.NodeID, count)
	for index := range queries {
		queries[index] = [2]graph.NodeID{ids[random.Intn(len(ids))], ids[random.Intn(len(ids))]}
	}
	return queries
}

func BenchmarkDijkstraGrid(b *testing.B) {
	network := geoGrid(b, 60, 60, 3)
	queries := benchmarkQueries(network, 64)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		query := queries[i%len(queries)]
		tree, _ := Dijkstra(network, query[0])
		_, _, _ = tree.PathTo(query[1])
	}
}

func BenchmarkAStarGrid(b *testing.B) {
	network := geoGrid(b, 60, 60, 3)
	queries := benchmarkQueries(network, 64)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		query := queries[i%len(queries)]
		_, _ = AStar(network, query[0], query[1])
	}
}
