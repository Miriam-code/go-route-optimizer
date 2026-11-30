package tsp

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

var ErrInvalidTour = errors.New("tour must be a closed route with unique clients")

func improves(candidate, current float64) bool {
	tolerance := 1e-12 * math.Max(1, math.Abs(current))
	return candidate < current-tolerance
}

func TwoOpt(matrix *distance.Matrix, initial Tour) (Tour, error) {
	currentCost, err := validateTour(matrix, initial)
	if err != nil {
		return Tour{}, err
	}
	order := append([]graph.NodeID(nil), initial.Order...)

	for {
		bestCost := currentCost
		bestLeft, bestRight := -1, -1
		// Préfixes sur les arêtes de la tournée : coût dans le sens parcouru,
		// coût dans le sens inverse, et nombre d'arêtes non inversables.
		// Inverser order[left+1..right] remplace les arêtes internes du sens
		// parcouru par celles du sens inverse : il faut retirer les premières
		// et ajouter les secondes (les deux diffèrent si la matrice est asymétrique).
		forwardPrefix := make([]float64, len(order))
		reversedPrefix := make([]float64, len(order))
		unavailablePrefix := make([]int, len(order))
		for edge := 0; edge < len(order)-1; edge++ {
			forwardPrefix[edge+1] = forwardPrefix[edge]
			if forwardCost, reachable := matrix.Distance(order[edge], order[edge+1]); reachable {
				forwardPrefix[edge+1] += forwardCost
			}
			reversedPrefix[edge+1] = reversedPrefix[edge]
			unavailablePrefix[edge+1] = unavailablePrefix[edge]
			reverseCost, reachable := matrix.Distance(order[edge+1], order[edge])
			if reachable {
				reversedPrefix[edge+1] += reverseCost
			} else {
				unavailablePrefix[edge+1]++
			}
		}

		for left := 0; left+2 < len(order); left++ {
			oldLeft, _ := matrix.Distance(order[left], order[left+1])
			for right := left + 2; right < len(order)-1; right++ {
				if unavailablePrefix[right]-unavailablePrefix[left+1] > 0 {
					continue
				}
				newLeft, leftReachable := matrix.Distance(order[left], order[right])
				newRight, rightReachable := matrix.Distance(order[left+1], order[right+1])
				if !leftReachable || !rightReachable {
					continue
				}
				oldRight, _ := matrix.Distance(order[right], order[right+1])
				forwardInternal := forwardPrefix[right] - forwardPrefix[left+1]
				reversedInternal := reversedPrefix[right] - reversedPrefix[left+1]
				candidateCost := currentCost - oldLeft - oldRight + newLeft + newRight - forwardInternal + reversedInternal
				if improves(candidateCost, bestCost) {
					bestCost = candidateCost
					bestLeft, bestRight = left, right
				}
			}
		}

		if bestLeft < 0 {
			return Tour{Order: order, Distance: currentCost}, nil
		}
		for left, right := bestLeft+1, bestRight; left < right; left, right = left+1, right-1 {
			order[left], order[right] = order[right], order[left]
		}
		currentCost, err = routeCost(matrix, order)
		if err != nil {
			return Tour{}, err
		}
	}
}

func OrOpt(matrix *distance.Matrix, initial Tour) (Tour, error) {
	currentCost, err := validateTour(matrix, initial)
	if err != nil {
		return Tour{}, err
	}
	order := append([]graph.NodeID(nil), initial.Order...)

	for {
		bestCost := currentCost
		var bestOrder []graph.NodeID
		clientCount := len(order) - 2
		for chainLength := 1; chainLength <= 3 && chainLength <= clientCount; chainLength++ {
			for start := 1; start+chainLength < len(order); start++ {
				predecessor := order[start-1]
				first := order[start]
				last := order[start+chainLength-1]
				successor := order[start+chainLength]
				oldFirst, _ := matrix.Distance(predecessor, first)
				oldLast, _ := matrix.Distance(last, successor)
				newGap, gapReachable := matrix.Distance(predecessor, successor)
				if !gapReachable {
					continue
				}
				removed := make([]graph.NodeID, 0, len(order)-chainLength)
				removed = append(removed, order[:start]...)
				removed = append(removed, order[start+chainLength:]...)

				for edge := 0; edge+1 < len(removed); edge++ {
					oldInsertionEdge, edgeReachable := matrix.Distance(removed[edge], removed[edge+1])
					newFirst, firstReachable := matrix.Distance(removed[edge], first)
					newLast, lastReachable := matrix.Distance(last, removed[edge+1])
					if !edgeReachable || !firstReachable || !lastReachable {
						continue
					}
					candidateCost := currentCost - oldFirst - oldLast + newGap - oldInsertionEdge + newFirst + newLast
					if !improves(candidateCost, bestCost) {
						continue
					}
					candidate := make([]graph.NodeID, 0, len(order))
					candidate = append(candidate, removed[:edge+1]...)
					candidate = append(candidate, order[start:start+chainLength]...)
					candidate = append(candidate, removed[edge+1:]...)
					bestCost = candidateCost
					bestOrder = candidate
				}
			}
		}

		if bestOrder == nil {
			return Tour{Order: order, Distance: currentCost}, nil
		}
		order = bestOrder
		currentCost, err = routeCost(matrix, order)
		if err != nil {
			return Tour{}, err
		}
	}
}

func validateTour(matrix *distance.Matrix, tour Tour) (float64, error) {
	if matrix == nil {
		return 0, errors.New("distance matrix is nil")
	}
	nodeIDs := matrix.NodeIDs()
	if len(tour.Order) != len(nodeIDs)+1 || len(tour.Order) < 2 || tour.Order[0] != tour.Order[len(tour.Order)-1] {
		return 0, ErrInvalidTour
	}
	seen := make(map[graph.NodeID]bool, len(tour.Order)-1)
	for _, id := range tour.Order[:len(tour.Order)-1] {
		if seen[id] {
			return 0, fmt.Errorf("%w: repeated node %d", ErrInvalidTour, id)
		}
		seen[id] = true
	}
	for _, id := range nodeIDs {
		if !seen[id] {
			return 0, fmt.Errorf("%w: missing node %d", ErrInvalidTour, id)
		}
	}
	return routeCost(matrix, tour.Order)
}

func routeCost(matrix *distance.Matrix, order []graph.NodeID) (float64, error) {
	cost := 0.0
	for index := 0; index+1 < len(order); index++ {
		legCost, reachable := matrix.Distance(order[index], order[index+1])
		if !reachable {
			return 0, fmt.Errorf("%w: no distance from %d to %d", ErrInvalidTour, order[index], order[index+1])
		}
		cost += legCost
	}
	return cost, nil
}
