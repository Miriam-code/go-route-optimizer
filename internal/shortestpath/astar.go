package shortestpath

import (
	"container/heap"
	"fmt"
	"math"

	"go-route-optimizer/internal/graph"
)

// Même rayon que dans internal/osm, pour que l'heuristique ne surestime jamais.
const earthRadiusMeters = 6371008.8

type Result struct {
	Path     []graph.NodeID
	Distance float64
	Found    bool
	Expanded int // nombre de nœuds explorés
}

// HaversineMeters renvoie la distance à vol d'oiseau entre deux nœuds.
func HaversineMeters(from, to graph.Node) float64 {
	lat1 := from.Latitude * math.Pi / 180
	lat2 := to.Latitude * math.Pi / 180
	dLat := lat2 - lat1
	dLon := (to.Longitude - from.Longitude) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	a = math.Min(1, a)
	return earthRadiusMeters * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

type astarItem struct {
	node     graph.NodeID
	priority float64 // coût parcouru + estimation restante
	cost     float64 // coût parcouru
}

type astarQueue []astarItem

func (q astarQueue) Len() int           { return len(q) }
func (q astarQueue) Less(i, j int) bool { return q[i].priority < q[j].priority }
func (q astarQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *astarQueue) Push(x any)        { *q = append(*q, x.(astarItem)) }
func (q *astarQueue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

// AStar cherche le plus court chemin de source à target.
func AStar(network *graph.Graph, source, target graph.NodeID) (Result, error) {
	if network == nil || !network.HasNode(source) {
		return Result{}, fmt.Errorf("source %d: %w", source, graph.ErrNodeNotFound)
	}
	targetNode, ok := network.Node(target)
	if !ok {
		return Result{}, fmt.Errorf("target %d: %w", target, graph.ErrNodeNotFound)
	}
	estimate := func(id graph.NodeID) float64 {
		node, _ := network.Node(id)
		return HaversineMeters(node, targetNode)
	}

	costs := map[graph.NodeID]float64{source: 0}
	previous := map[graph.NodeID]graph.NodeID{}
	queue := &astarQueue{{node: source, priority: estimate(source)}}
	result := Result{}

	for queue.Len() > 0 {
		current := heap.Pop(queue).(astarItem)
		if current.cost != costs[current.node] {
			continue // entrée obsolète
		}
		result.Expanded++

		if current.node == target {
			result.Found = true
			result.Distance = current.cost
			result.Path = buildPath(previous, source, target)
			return result, nil
		}

		neighbors, _ := network.Neighbors(current.node)
		for _, edge := range neighbors {
			newCost := current.cost + edge.Weight
			if oldCost, seen := costs[edge.To]; !seen || newCost < oldCost {
				costs[edge.To] = newCost
				previous[edge.To] = current.node
				heap.Push(queue, astarItem{node: edge.To, priority: newCost + estimate(edge.To), cost: newCost})
			}
		}
	}
	return result, nil // cible inaccessible
}

func buildPath(previous map[graph.NodeID]graph.NodeID, source, target graph.NodeID) []graph.NodeID {
	path := []graph.NodeID{target}
	for current := target; current != source; {
		current = previous[current]
		path = append([]graph.NodeID{current}, path...)
	}
	return path
}
