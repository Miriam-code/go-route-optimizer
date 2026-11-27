package tsp

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

var ErrNoTour = errors.New("no complete tour exists with the available directed distances")

type Tour struct {
	Order    []graph.NodeID
	Distance float64
}

func NearestNeighbor(matrix *distance.Matrix, depot graph.NodeID) (Tour, error) {
	if matrix == nil {
		return Tour{}, errors.New("distance matrix is nil")
	}
	nodeIDs := matrix.NodeIDs()
	if _, exists := matrix.Distance(depot, depot); !exists {
		return Tour{}, fmt.Errorf("depot %d is not in the distance matrix", depot)
	}

	tour := Tour{Order: []graph.NodeID{depot}}
	visited := map[graph.NodeID]bool{depot: true}
	current := depot
	for len(visited) < len(nodeIDs) {
		var next graph.NodeID
		bestDistance := math.Inf(1)
		found := false
		for _, candidate := range nodeIDs {
			if visited[candidate] {
				continue
			}
			candidateDistance, reachable := matrix.Distance(current, candidate)
			if reachable && (!found || candidateDistance < bestDistance) {
				next = candidate
				bestDistance = candidateDistance
				found = true
			}
		}
		if !found {
			return Tour{}, ErrNoTour
		}
		tour.Order = append(tour.Order, next)
		tour.Distance += bestDistance
		visited[next] = true
		current = next
	}

	returnDistance, reachable := matrix.Distance(current, depot)
	if !reachable {
		return Tour{}, ErrNoTour
	}
	tour.Order = append(tour.Order, depot)
	tour.Distance += returnDistance
	return tour, nil
}
