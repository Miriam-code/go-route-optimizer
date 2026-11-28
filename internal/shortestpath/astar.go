package shortestpath

import (
	"container/heap"
	"fmt"
	"math"

	"go-route-optimizer/internal/graph"
)

// earthRadiusMeters doit rester identique à celui de internal/osm : les poids
// des arêtes importées sont des distances haversine calculées avec ce rayon,
// ce qui rend l'heuristique à vol d'oiseau admissible et cohérente.
const earthRadiusMeters = 6371008.8

// Heuristic estime le coût restant entre deux nœuds. Pour garantir un chemin
// optimal, elle ne doit jamais surestimer le coût réel (admissible) et doit
// respecter h(u) <= w(u,v) + h(v) (cohérente).
type Heuristic func(from, to graph.Node) float64

// Result décrit le chemin trouvé par A*.
type Result struct {
	Path     []graph.NodeID
	Distance float64
	Found    bool
	// Expanded compte les nœuds définitivement traités, utile pour comparer
	// A* et Dijkstra sur les mêmes requêtes.
	Expanded int
}

// HaversineMeters renvoie la distance orthodromique (à vol d'oiseau) en mètres.
func HaversineMeters(from, to graph.Node) float64 {
	latitude1 := from.Latitude * math.Pi / 180
	latitude2 := to.Latitude * math.Pi / 180
	deltaLatitude := latitude2 - latitude1
	deltaLongitude := (to.Longitude - from.Longitude) * math.Pi / 180
	a := math.Sin(deltaLatitude/2)*math.Sin(deltaLatitude/2) +
		math.Cos(latitude1)*math.Cos(latitude2)*math.Sin(deltaLongitude/2)*math.Sin(deltaLongitude/2)
	a = math.Max(0, math.Min(1, a))
	return earthRadiusMeters * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// ZeroHeuristic transforme A* en Dijkstra avec arrêt anticipé.
func ZeroHeuristic(graph.Node, graph.Node) float64 { return 0 }

// AStar calcule le plus court chemin de source à target avec l'heuristique à
// vol d'oiseau sur les coordonnées OSM.
func AStar(network *graph.Graph, source, target graph.NodeID) (Result, error) {
	return AStarWithHeuristic(network, source, target, HaversineMeters)
}

type astarItem struct {
	node     graph.NodeID
	priority float64 // g + h
	cost     float64 // g
}

type astarQueue []astarItem

func (queue astarQueue) Len() int { return len(queue) }
func (queue astarQueue) Less(i, j int) bool {
	if queue[i].priority == queue[j].priority {
		// À priorité égale, préférer le nœud le plus avancé (g plus grand).
		if queue[i].cost == queue[j].cost {
			return queue[i].node < queue[j].node
		}
		return queue[i].cost > queue[j].cost
	}
	return queue[i].priority < queue[j].priority
}
func (queue astarQueue) Swap(i, j int) { queue[i], queue[j] = queue[j], queue[i] }
func (queue *astarQueue) Push(value any) {
	*queue = append(*queue, value.(astarItem))
}
func (queue *astarQueue) Pop() any {
	old := *queue
	last := old[len(old)-1]
	*queue = old[:len(old)-1]
	return last
}

// AStarWithHeuristic exécute A* avec une heuristique fournie.
func AStarWithHeuristic(network *graph.Graph, source, target graph.NodeID, heuristic Heuristic) (Result, error) {
	if network == nil || !network.HasNode(source) {
		return Result{}, fmt.Errorf("source %d: %w", source, graph.ErrNodeNotFound)
	}
	targetNode, exists := network.Node(target)
	if !exists {
		return Result{}, fmt.Errorf("target %d: %w", target, graph.ErrNodeNotFound)
	}
	if heuristic == nil {
		heuristic = ZeroHeuristic
	}

	estimates := make(map[graph.NodeID]float64)
	estimate := func(id graph.NodeID) float64 {
		if value, cached := estimates[id]; cached {
			return value
		}
		node, _ := network.Node(id)
		value := heuristic(node, targetNode)
		if math.IsNaN(value) || value < 0 {
			value = 0
		}
		estimates[id] = value
		return value
	}

	costs := map[graph.NodeID]float64{source: 0}
	previous := make(map[graph.NodeID]graph.NodeID)
	queue := astarQueue{{node: source, priority: estimate(source), cost: 0}}
	heap.Init(&queue)
	result := Result{}

	for queue.Len() > 0 {
		current := heap.Pop(&queue).(astarItem)
		if current.cost != costs[current.node] {
			continue // entrée périmée : un meilleur coût a été trouvé depuis
		}
		result.Expanded++

		if current.node == target {
			result.Found = true
			result.Distance = current.cost
			result.Path = reconstruct(previous, source, target)
			return result, nil
		}

		neighbors, _ := network.Neighbors(current.node)
		for _, edge := range neighbors {
			candidate := current.cost + edge.Weight
			if math.IsInf(candidate, 1) {
				continue
			}
			best, reached := costs[edge.To]
			if !reached || candidate < best {
				costs[edge.To] = candidate
				previous[edge.To] = current.node
				heap.Push(&queue, astarItem{node: edge.To, priority: candidate + estimate(edge.To), cost: candidate})
			}
		}
	}
	return result, nil
}

func reconstruct(previous map[graph.NodeID]graph.NodeID, source, target graph.NodeID) []graph.NodeID {
	path := []graph.NodeID{target}
	for current := target; current != source; {
		current = previous[current]
		path = append(path, current)
	}
	for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
		path[left], path[right] = path[right], path[left]
	}
	return path
}
