package shortestpath

import (
	"container/heap"
	"fmt"
	"math"

	"go-route-optimizer/internal/graph"
)

type Tree struct {
	Source    graph.NodeID
	Distances map[graph.NodeID]float64
	Previous  map[graph.NodeID]graph.NodeID
}

type queueItem struct {
	node     graph.NodeID
	distance float64
}

type priorityQueue []queueItem

func (queue priorityQueue) Len() int { return len(queue) }
func (queue priorityQueue) Less(i, j int) bool {
	if queue[i].distance == queue[j].distance {
		return queue[i].node < queue[j].node
	}
	return queue[i].distance < queue[j].distance
}
func (queue priorityQueue) Swap(i, j int) { queue[i], queue[j] = queue[j], queue[i] }
func (queue *priorityQueue) Push(value any) {
	*queue = append(*queue, value.(queueItem))
}
func (queue *priorityQueue) Pop() any {
	old := *queue
	last := old[len(old)-1]
	*queue = old[:len(old)-1]
	return last
}

func Dijkstra(network *graph.Graph, source graph.NodeID) (*Tree, error) {
	if network == nil || !network.HasNode(source) {
		return nil, fmt.Errorf("source %d: %w", source, graph.ErrNodeNotFound)
	}

	tree := &Tree{
		Source:    source,
		Distances: map[graph.NodeID]float64{source: 0},
		Previous:  make(map[graph.NodeID]graph.NodeID),
	}
	queue := priorityQueue{{node: source, distance: 0}}
	heap.Init(&queue)

	for queue.Len() > 0 {
		current := heap.Pop(&queue).(queueItem)
		knownDistance := tree.Distances[current.node]
		if current.distance != knownDistance {
			continue
		}

		neighbors, _ := network.Neighbors(current.node)
		for _, edge := range neighbors {
			candidate := current.distance + edge.Weight
			if math.IsInf(candidate, 1) {
				continue
			}
			bestDistance, reached := tree.Distances[edge.To]
			if !reached || candidate < bestDistance {
				tree.Distances[edge.To] = candidate
				tree.Previous[edge.To] = current.node
				heap.Push(&queue, queueItem{node: edge.To, distance: candidate})
			}
		}
	}
	return tree, nil
}

func (tree *Tree) PathTo(target graph.NodeID) ([]graph.NodeID, float64, bool) {
	distance, reachable := tree.Distances[target]
	if !reachable {
		return nil, 0, false
	}

	path := []graph.NodeID{target}
	for current := target; current != tree.Source; {
		previous, exists := tree.Previous[current]
		if !exists {
			return nil, 0, false
		}
		path = append(path, previous)
		current = previous
	}
	for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
		path[left], path[right] = path[right], path[left]
	}
	return path, distance, true
}
