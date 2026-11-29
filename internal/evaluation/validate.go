package evaluation

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/tsp"
	"go-route-optimizer/internal/vrp"
)

// Ces vérifications sont volontairement indépendantes du code des
// algorithmes : le banc d'essai ne fait pas confiance aux distances qu'ils
// annoncent et recalcule tout depuis la matrice.

var ErrInvalidSolution = errors.New("invalid solution")

// distanceTolerance absorbe les erreurs d'arrondi des sommes de float64.
func sameDistance(a, b float64) bool {
	return math.Abs(a-b) <= 1e-6*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

func legsCost(matrix *distance.Matrix, order []graph.NodeID) (float64, error) {
	total := 0.0
	for i := 0; i+1 < len(order); i++ {
		leg, ok := matrix.Distance(order[i], order[i+1])
		if !ok {
			return 0, fmt.Errorf("%w: no distance from %d to %d", ErrInvalidSolution, order[i], order[i+1])
		}
		total += leg
	}
	return total, nil
}

// CheckTour vérifie qu'une tournée part du dépôt, visite chaque point de la
// matrice exactement une fois, revient au dépôt et annonce la bonne distance.
func CheckTour(matrix *distance.Matrix, depot graph.NodeID, tour tsp.Tour) error {
	nodes := matrix.NodeIDs()
	if len(tour.Order) != len(nodes)+1 || tour.Order[0] != depot || tour.Order[len(tour.Order)-1] != depot {
		return fmt.Errorf("%w: tour must start and end at depot %d and contain %d stops", ErrInvalidSolution, depot, len(nodes))
	}
	seen := make(map[graph.NodeID]bool, len(nodes))
	for _, id := range tour.Order[:len(tour.Order)-1] {
		if seen[id] {
			return fmt.Errorf("%w: node %d visited twice", ErrInvalidSolution, id)
		}
		seen[id] = true
	}
	for _, id := range nodes {
		if !seen[id] {
			return fmt.Errorf("%w: node %d not visited", ErrInvalidSolution, id)
		}
	}
	cost, err := legsCost(matrix, tour.Order)
	if err != nil {
		return err
	}
	if !sameDistance(cost, tour.Distance) {
		return fmt.Errorf("%w: announced distance %.3f, recomputed %.3f", ErrInvalidSolution, tour.Distance, cost)
	}
	return nil
}

// CheckVRP vérifie que chaque client est servi par une seule tournée, que
// chaque tournée part du dépôt et y revient, que les capacités et le nombre
// de véhicules sont respectés, et que charges et distances sont exactes.
func CheckVRP(matrix *distance.Matrix, problem vrp.Problem, solution vrp.Solution) error {
	demand := make(map[graph.NodeID]int, len(problem.Customers))
	for _, c := range problem.Customers {
		demand[c.Node] = c.Demand
	}
	served := make(map[graph.NodeID]bool, len(problem.Customers))
	total := 0.0
	for index, route := range solution.Routes {
		order := route.Order
		if len(order) < 3 || order[0] != problem.Depot || order[len(order)-1] != problem.Depot {
			return fmt.Errorf("%w: route %d must start and end at the depot and serve a customer", ErrInvalidSolution, index)
		}
		load := 0
		for _, id := range order[1 : len(order)-1] {
			d, isCustomer := demand[id]
			if !isCustomer {
				return fmt.Errorf("%w: route %d visits unknown node %d", ErrInvalidSolution, index, id)
			}
			if served[id] {
				return fmt.Errorf("%w: customer %d served twice", ErrInvalidSolution, id)
			}
			served[id] = true
			load += d
		}
		if load != route.Load {
			return fmt.Errorf("%w: route %d announces load %d, recomputed %d", ErrInvalidSolution, index, route.Load, load)
		}
		if load > problem.Capacity {
			return fmt.Errorf("%w: route %d load %d exceeds capacity %d", ErrInvalidSolution, index, load, problem.Capacity)
		}
		cost, err := legsCost(matrix, order)
		if err != nil {
			return err
		}
		if !sameDistance(cost, route.Distance) {
			return fmt.Errorf("%w: route %d announces %.3f, recomputed %.3f", ErrInvalidSolution, index, route.Distance, cost)
		}
		total += cost
	}
	if len(served) != len(problem.Customers) {
		return fmt.Errorf("%w: %d of %d customers served", ErrInvalidSolution, len(served), len(problem.Customers))
	}
	if !sameDistance(total, solution.TotalDistance) {
		return fmt.Errorf("%w: total distance %.3f, recomputed %.3f", ErrInvalidSolution, solution.TotalDistance, total)
	}
	if solution.VehiclesUsed != len(solution.Routes) {
		return fmt.Errorf("%w: %d vehicles announced for %d routes", ErrInvalidSolution, solution.VehiclesUsed, len(solution.Routes))
	}
	if problem.Vehicles > 0 && solution.VehiclesUsed > problem.Vehicles {
		return fmt.Errorf("%w: %d vehicles used, %d available", ErrInvalidSolution, solution.VehiclesUsed, problem.Vehicles)
	}
	return nil
}
