package evaluation

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/tsp"
)

// MaxExactClients borne la taille des instances résolues exactement :
// Held-Karp coûte O(2^n · n²) en temps et O(2^n · n) en mémoire.
const MaxExactClients = 16

var ErrTooLarge = errors.New("instance too large for the exact solver")

// ExactTSP résout le TSP de façon optimale par programmation dynamique
// (Held & Karp, 1962). Il sert de référence pour mesurer l'écart des
// heuristiques sur les petites instances. Les distances peuvent être
// asymétriques ; les paires inaccessibles sont exclues.
//
// best[mask][j] = coût minimal pour partir du dépôt, visiter exactement les
// clients de mask et finir sur le client j (j ∈ mask).
func ExactTSP(matrix *distance.Matrix, depot graph.NodeID) (tsp.Tour, error) {
	if matrix == nil {
		return tsp.Tour{}, errors.New("distance matrix is nil")
	}
	if _, ok := matrix.Distance(depot, depot); !ok {
		return tsp.Tour{}, fmt.Errorf("depot %d is not in the distance matrix", depot)
	}
	nodes := []graph.NodeID{depot}
	for _, id := range matrix.NodeIDs() {
		if id != depot {
			nodes = append(nodes, id)
		}
	}
	clients := len(nodes) - 1
	if clients > MaxExactClients {
		return tsp.Tour{}, fmt.Errorf("%w: %d clients (max %d)", ErrTooLarge, clients, MaxExactClients)
	}
	if clients == 0 {
		return tsp.Tour{Order: []graph.NodeID{depot, depot}}, nil
	}

	// Copie dense des distances (indice 0 = dépôt) : la boucle principale
	// fait des millions d'accès, autant éviter les recherches dans des maps.
	inf := math.Inf(1)
	table := make([][]float64, len(nodes))
	for from := range nodes {
		table[from] = make([]float64, len(nodes))
		for to := range nodes {
			value, ok := matrix.Distance(nodes[from], nodes[to])
			if !ok {
				value = inf
			}
			table[from][to] = value
		}
	}
	dist := func(from, to int) float64 { return table[from][to] }

	full := 1 << clients
	best := make([][]float64, full)
	parent := make([][]int8, full)
	for mask := range best {
		best[mask] = make([]float64, clients)
		parent[mask] = make([]int8, clients)
		for j := range best[mask] {
			best[mask][j] = inf
			parent[mask][j] = -1
		}
	}
	for j := range clients {
		best[1<<j][j] = dist(0, j+1)
	}

	for mask := 1; mask < full; mask++ {
		for last := range clients {
			cost := best[mask][last]
			if mask&(1<<last) == 0 || math.IsInf(cost, 1) {
				continue
			}
			for next := range clients {
				if mask&(1<<next) != 0 {
					continue
				}
				step := dist(last+1, next+1)
				if math.IsInf(step, 1) {
					continue
				}
				nextMask := mask | 1<<next
				if candidate := cost + step; candidate < best[nextMask][next] {
					best[nextMask][next] = candidate
					parent[nextMask][next] = int8(last)
				}
			}
		}
	}

	all := full - 1
	bestCost, bestLast := inf, -1
	for last := range clients {
		if candidate := best[all][last] + dist(last+1, 0); candidate < bestCost {
			bestCost, bestLast = candidate, last
		}
	}
	if bestLast < 0 {
		return tsp.Tour{}, tsp.ErrNoTour
	}

	// Reconstruction à rebours.
	order := make([]graph.NodeID, clients+2)
	order[0], order[clients+1] = depot, depot
	mask, last := all, bestLast
	for position := clients; position >= 1; position-- {
		order[position] = nodes[last+1]
		previous := int(parent[mask][last])
		mask &^= 1 << last
		last = previous
	}
	return tsp.Tour{Order: order, Distance: bestCost}, nil
}
