package shortestpath

import (
	"container/heap"
	"fmt"

	"go-route-optimizer/internal/graph"
)

// DijkstraTo cherche le plus court chemin de source à target et s'arrête dès
// que la cible est extraite de la file. Il compte les nœuds explorés comme
// AStar, ce qui permet de comparer les deux algorithmes à conditions égales
// (même arrêt anticipé, même type de résultat).
//
// Dijkstra (calcul de l'arbre complet) reste utilisé pour la matrice de
// distances, où l'on a besoin des distances vers plusieurs cibles.
func DijkstraTo(network *graph.Graph, source, target graph.NodeID) (Result, error) {
	if network == nil || !network.HasNode(source) {
		return Result{}, fmt.Errorf("source %d: %w", source, graph.ErrNodeNotFound)
	}
	if !network.HasNode(target) {
		return Result{}, fmt.Errorf("target %d: %w", target, graph.ErrNodeNotFound)
	}

	distances := map[graph.NodeID]float64{source: 0}
	previous := map[graph.NodeID]graph.NodeID{}
	queue := priorityQueue{{node: source, distance: 0}}
	result := Result{}

	for queue.Len() > 0 {
		current := heap.Pop(&queue).(queueItem)
		if current.distance != distances[current.node] {
			continue // entrée obsolète
		}
		result.Expanded++

		if current.node == target {
			result.Found = true
			result.Distance = current.distance
			result.Path = buildPath(previous, source, target)
			return result, nil
		}

		neighbors, _ := network.Neighbors(current.node)
		for _, edge := range neighbors {
			candidate := current.distance + edge.Weight
			if best, seen := distances[edge.To]; !seen || candidate < best {
				distances[edge.To] = candidate
				previous[edge.To] = current.node
				heap.Push(&queue, queueItem{node: edge.To, distance: candidate})
			}
		}
	}
	return result, nil // cible inaccessible
}
