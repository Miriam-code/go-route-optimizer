// Package vrp résout le problème de tournées de véhicules avec contrainte de
// capacité (CVRP) par l'heuristique des économies de Clarke & Wright.
package vrp

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

var (
	ErrInvalidInput   = errors.New("invalid VRP input")
	ErrInfeasible     = errors.New("VRP instance is infeasible")
	ErrTooManyRoutes  = errors.New("not enough vehicles for the routes built by Clarke & Wright")
	ErrUnreachable    = errors.New("customer cannot be reached from or return to the depot")
	ErrDemandTooLarge = errors.New("customer demand exceeds vehicle capacity")
)

// Customer est un point de livraison avec sa demande.
type Customer struct {
	Node   graph.NodeID
	Demand int
}

// Problem décrit une instance CVRP. Vehicles <= 0 signifie « flotte illimitée ».
type Problem struct {
	Depot     graph.NodeID
	Customers []Customer
	Vehicles  int
	Capacity  int
}

// Route est la tournée d'un véhicule : Order commence et finit au dépôt.
type Route struct {
	Order    []graph.NodeID
	Load     int
	Distance float64
}

// Solution regroupe les tournées de tous les véhicules.
type Solution struct {
	Routes        []Route
	TotalDistance float64
	VehiclesUsed  int
}

type saving struct {
	from, to int // indices dans Problem.Customers
	value    float64
}

type workRoute struct {
	customers []int
	load      int
}

// ClarkeWright construit des tournées avec la version parallèle de
// l'algorithme des économies.
//
// Les distances routières pouvant être asymétriques (sens uniques), l'économie
// est calculée pour un arc orienté i -> j :
//
//	s(i,j) = d(i,0) + d(0,j) - d(i,j)
//
// et une fusion n'est faite que si i termine une tournée et j commence une
// autre, sans inverser de tournée (l'inversion changerait son coût).
func ClarkeWright(matrix *distance.Matrix, problem Problem) (Solution, error) {
	if err := validate(matrix, problem); err != nil {
		return Solution{}, err
	}
	customers := problem.Customers
	depot := problem.Depot
	if len(customers) == 0 {
		return Solution{}, nil
	}

	routes := make([]*workRoute, len(customers))
	routeOf := make([]int, len(customers)) // client -> index de tournée
	for index, customer := range customers {
		routes[index] = &workRoute{customers: []int{index}, load: customer.Demand}
		routeOf[index] = index
	}

	savings := make([]saving, 0, len(customers)*(len(customers)-1))
	for i, from := range customers {
		toDepot, _ := matrix.Distance(from.Node, depot)
		for j, to := range customers {
			if i == j {
				continue
			}
			direct, reachable := matrix.Distance(from.Node, to.Node)
			if !reachable {
				continue
			}
			fromDepot, _ := matrix.Distance(depot, to.Node)
			value := toDepot + fromDepot - direct
			if value > 0 {
				savings = append(savings, saving{from: i, to: j, value: value})
			}
		}
	}
	sort.SliceStable(savings, func(a, b int) bool {
		if savings[a].value != savings[b].value {
			return savings[a].value > savings[b].value
		}
		if savings[a].from != savings[b].from {
			return savings[a].from < savings[b].from
		}
		return savings[a].to < savings[b].to
	})

	for _, candidate := range savings {
		left, right := routeOf[candidate.from], routeOf[candidate.to]
		if left == right {
			continue
		}
		first, second := routes[left], routes[right]
		if first.customers[len(first.customers)-1] != candidate.from || second.customers[0] != candidate.to {
			continue
		}
		if first.load+second.load > problem.Capacity {
			continue
		}
		first.customers = append(first.customers, second.customers...)
		first.load += second.load
		for _, customer := range second.customers {
			routeOf[customer] = left
		}
		routes[right] = nil
	}

	solution := Solution{}
	for _, route := range routes {
		if route == nil {
			continue
		}
		built := Route{Order: make([]graph.NodeID, 0, len(route.customers)+2), Load: route.load}
		built.Order = append(built.Order, depot)
		for _, customer := range route.customers {
			built.Order = append(built.Order, customers[customer].Node)
		}
		built.Order = append(built.Order, depot)
		cost, err := RouteDistance(matrix, built.Order)
		if err != nil {
			return Solution{}, err
		}
		built.Distance = cost
		solution.Routes = append(solution.Routes, built)
		solution.TotalDistance += cost
	}
	solution.VehiclesUsed = len(solution.Routes)

	if problem.Vehicles > 0 && solution.VehiclesUsed > problem.Vehicles {
		return solution, fmt.Errorf("%w: %d routes needed, %d vehicles available", ErrTooManyRoutes, solution.VehiclesUsed, problem.Vehicles)
	}
	return solution, nil
}

// RouteDistance renvoie la longueur d'une séquence orientée de nœuds.
func RouteDistance(matrix *distance.Matrix, order []graph.NodeID) (float64, error) {
	total := 0.0
	for index := 0; index+1 < len(order); index++ {
		value, reachable := matrix.Distance(order[index], order[index+1])
		if !reachable {
			return 0, fmt.Errorf("%w: no path %d -> %d", ErrUnreachable, order[index], order[index+1])
		}
		total += value
	}
	return total, nil
}

func validate(matrix *distance.Matrix, problem Problem) error {
	if matrix == nil {
		return fmt.Errorf("%w: distance matrix is nil", ErrInvalidInput)
	}
	if problem.Capacity <= 0 {
		return fmt.Errorf("%w: capacity must be positive", ErrInvalidInput)
	}
	if _, exists := matrix.Distance(problem.Depot, problem.Depot); !exists {
		return fmt.Errorf("%w: depot %d is not in the distance matrix", ErrInvalidInput, problem.Depot)
	}

	seen := make(map[graph.NodeID]bool, len(problem.Customers))
	totalDemand := 0
	for _, customer := range problem.Customers {
		if customer.Node == problem.Depot {
			return fmt.Errorf("%w: customer %d is the depot", ErrInvalidInput, customer.Node)
		}
		if seen[customer.Node] {
			return fmt.Errorf("%w: duplicate customer %d", ErrInvalidInput, customer.Node)
		}
		seen[customer.Node] = true
		if customer.Demand < 0 {
			return fmt.Errorf("%w: negative demand for customer %d", ErrInvalidInput, customer.Node)
		}
		if _, exists := matrix.Distance(customer.Node, customer.Node); !exists {
			return fmt.Errorf("%w: customer %d is not in the distance matrix", ErrInvalidInput, customer.Node)
		}
		if customer.Demand > problem.Capacity {
			return fmt.Errorf("%w (%w): customer %d demands %d, capacity %d", ErrInfeasible, ErrDemandTooLarge, customer.Node, customer.Demand, problem.Capacity)
		}
		if _, out := matrix.Distance(problem.Depot, customer.Node); !out {
			return fmt.Errorf("%w (%w): depot -> %d", ErrInfeasible, ErrUnreachable, customer.Node)
		}
		if _, back := matrix.Distance(customer.Node, problem.Depot); !back {
			return fmt.Errorf("%w (%w): %d -> depot", ErrInfeasible, ErrUnreachable, customer.Node)
		}
		totalDemand += customer.Demand
	}
	if problem.Vehicles > 0 {
		minimum := int(math.Ceil(float64(totalDemand) / float64(problem.Capacity)))
		if minimum > problem.Vehicles {
			return fmt.Errorf("%w: total demand %d needs at least %d vehicles of capacity %d, only %d available",
				ErrInfeasible, totalDemand, minimum, problem.Capacity, problem.Vehicles)
		}
	}
	return nil
}
