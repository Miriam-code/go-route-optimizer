package evaluation

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"time"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
)

// ShortestPathRow est une mesure d'un algorithme sur une paire origine-destination.
type ShortestPathRow struct {
	Map       string
	Nodes     int
	Edges     int
	Source    graph.NodeID
	Target    graph.NodeID
	Algorithm string
	Found     bool
	Distance  float64 // mètres
	Expanded  int     // nœuds extraits de la file
	Time      time.Duration
}

func (ShortestPathRow) header() []string {
	return []string{"map", "nodes", "edges", "source", "target", "algorithm", "found", "distance_m", "expanded_nodes", "median_time_us"}
}

func (r ShortestPathRow) record() []string {
	return []string{r.Map, itoa(r.Nodes), itoa(r.Edges), id(r.Source), id(r.Target), r.Algorithm,
		strconv.FormatBool(r.Found), ftoa(r.Distance), itoa(r.Expanded), ftoa(micros(r.Time))}
}

// RandomPairs tire `count` paires origine-destination distinctes. Même graine
// = mêmes paires, pour que Dijkstra et A* soient testés sur les mêmes requêtes.
func RandomPairs(network *graph.Graph, count int, seed int64) ([][2]graph.NodeID, error) {
	ids := network.NodeIDs()
	if len(ids) < 2 {
		return nil, errors.New("graph needs at least two nodes")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	random := rand.New(rand.NewSource(seed))
	pairs := make([][2]graph.NodeID, 0, count)
	for len(pairs) < count {
		source, target := ids[random.Intn(len(ids))], ids[random.Intn(len(ids))]
		if source != target {
			pairs = append(pairs, [2]graph.NodeID{source, target})
		}
	}
	return pairs, nil
}

// CountEdges renvoie le nombre d'arcs orientés du graphe.
func CountEdges(network *graph.Graph) int {
	total := 0
	for _, node := range network.NodeIDs() {
		edges, _ := network.Neighbors(node)
		total += len(edges)
	}
	return total
}

// CompareShortestPaths lance Dijkstra (arrêt à la cible) et A* sur les mêmes
// paires. Une divergence de distance signale un bug et renvoie une erreur.
func CompareShortestPaths(network *graph.Graph, mapName string, pairs [][2]graph.NodeID, repeats int) ([]ShortestPathRow, error) {
	algorithms := []struct {
		name string
		run  func(*graph.Graph, graph.NodeID, graph.NodeID) (shortestpath.Result, error)
	}{
		{"dijkstra", shortestpath.DijkstraTo},
		{"astar", shortestpath.AStar},
	}
	nodes, edges := len(network.NodeIDs()), CountEdges(network)

	var rows []ShortestPathRow
	for _, pair := range pairs {
		var results []shortestpath.Result
		for _, algorithm := range algorithms {
			var result shortestpath.Result
			elapsed, err := Measure(repeats, func() error {
				var err error
				result, err = algorithm.run(network, pair[0], pair[1])
				return err
			})
			if err != nil {
				return nil, fmt.Errorf("%s %d->%d: %w", algorithm.name, pair[0], pair[1], err)
			}
			results = append(results, result)
			rows = append(rows, ShortestPathRow{
				Map: mapName, Nodes: nodes, Edges: edges, Source: pair[0], Target: pair[1],
				Algorithm: algorithm.name, Found: result.Found, Distance: result.Distance,
				Expanded: result.Expanded, Time: elapsed,
			})
		}
		reference := results[0]
		for index, other := range results[1:] {
			if other.Found != reference.Found || (other.Found && !sameDistance(other.Distance, reference.Distance)) {
				return nil, fmt.Errorf("%d->%d: %s found=%v %.3f m, dijkstra found=%v %.3f m",
					pair[0], pair[1], algorithms[index+1].name, other.Found, other.Distance, reference.Found, reference.Distance)
			}
		}
	}
	return rows, nil
}
