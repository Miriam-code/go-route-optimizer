// Package vrp répartit les livraisons entre plusieurs véhicules de capacité
// limitée avec l'heuristique de Clarke & Wright.
package vrp

import (
	"errors"
	"fmt"
	"sort"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

var (
	ErrInvalidInput = errors.New("invalid VRP input")
	ErrInfeasible   = errors.New("VRP instance is infeasible")
)

type Customer struct {
	Node   graph.NodeID
	Demand int
}

type Problem struct {
	Depot     graph.NodeID
	Customers []Customer
	Vehicles  int // 0 = pas de limite
	Capacity  int
}

// Route commence et finit au dépôt.
type Route struct {
	Order    []graph.NodeID
	Load     int
	Distance float64
}

type Solution struct {
	Routes        []Route
	TotalDistance float64
	VehiclesUsed  int
}

type saving struct {
	from, to int // indices des clients
	value    float64
}

// ClarkeWright part d'une tournée par client, puis fusionne les tournées
// dans l'ordre des plus grandes économies s(i,j) = d(i,0) + d(0,j) - d(i,j).
// Comme les distances peuvent être différentes dans les deux sens, on relie
// seulement la fin d'une tournée au début d'une autre.
func ClarkeWright(matrix *distance.Matrix, problem Problem) (Solution, error) {
	if err := check(matrix, problem); err != nil {
		return Solution{}, err
	}
	customers := problem.Customers
	depot := problem.Depot

	// Au départ : une tournée par client.
	routes := make([][]int, len(customers))
	loads := make([]int, len(customers))
	routeOf := make([]int, len(customers))
	for i, c := range customers {
		routes[i] = []int{i}
		loads[i] = c.Demand
		routeOf[i] = i
	}

	// Calcul des économies.
	var savings []saving
	for i, a := range customers {
		aToDepot, _ := matrix.Distance(a.Node, depot)
		for j, b := range customers {
			direct, ok := matrix.Distance(a.Node, b.Node)
			if i == j || !ok {
				continue
			}
			depotToB, _ := matrix.Distance(depot, b.Node)
			if value := aToDepot + depotToB - direct; value > 0 {
				savings = append(savings, saving{i, j, value})
			}
		}
	}
	sort.Slice(savings, func(x, y int) bool { return savings[x].value > savings[y].value })

	// Fusions.
	for _, s := range savings {
		left, right := routeOf[s.from], routeOf[s.to]
		if left == right || loads[left]+loads[right] > problem.Capacity {
			continue
		}
		first, second := routes[left], routes[right]
		if first[len(first)-1] != s.from || second[0] != s.to {
			continue // i doit finir sa tournée et j commencer la sienne
		}
		routes[left] = append(first, second...)
		loads[left] += loads[right]
		for _, c := range second {
			routeOf[c] = left
		}
		routes[right] = nil
	}

	// Construction du résultat.
	solution := Solution{}
	for index, route := range routes {
		if route == nil {
			continue
		}
		order := []graph.NodeID{depot}
		for _, c := range route {
			order = append(order, customers[c].Node)
		}
		order = append(order, depot)
		cost := RouteDistance(matrix, order)
		solution.Routes = append(solution.Routes, Route{Order: order, Load: loads[index], Distance: cost})
		solution.TotalDistance += cost
	}
	solution.VehiclesUsed = len(solution.Routes)

	if problem.Vehicles > 0 && solution.VehiclesUsed > problem.Vehicles {
		return solution, fmt.Errorf("%w: %d routes needed, %d vehicles available", ErrInfeasible, solution.VehiclesUsed, problem.Vehicles)
	}
	return solution, nil
}

// RouteDistance additionne les distances le long d'une tournée.
func RouteDistance(matrix *distance.Matrix, order []graph.NodeID) float64 {
	total := 0.0
	for i := 0; i+1 < len(order); i++ {
		d, _ := matrix.Distance(order[i], order[i+1])
		total += d
	}
	return total
}

func check(matrix *distance.Matrix, problem Problem) error {
	if matrix == nil || problem.Capacity <= 0 {
		return fmt.Errorf("%w: missing matrix or capacity", ErrInvalidInput)
	}
	if _, ok := matrix.Distance(problem.Depot, problem.Depot); !ok {
		return fmt.Errorf("%w: depot %d not in matrix", ErrInvalidInput, problem.Depot)
	}
	seen := map[graph.NodeID]bool{problem.Depot: true}
	for _, c := range problem.Customers {
		if seen[c.Node] {
			return fmt.Errorf("%w: customer %d is duplicated or is the depot", ErrInvalidInput, c.Node)
		}
		seen[c.Node] = true
		if _, ok := matrix.Distance(c.Node, c.Node); !ok {
			return fmt.Errorf("%w: customer %d not in matrix", ErrInvalidInput, c.Node)
		}
		if c.Demand < 0 || c.Demand > problem.Capacity {
			return fmt.Errorf("%w: customer %d demand %d, capacity %d", ErrInfeasible, c.Node, c.Demand, problem.Capacity)
		}
		_, out := matrix.Distance(problem.Depot, c.Node)
		_, back := matrix.Distance(c.Node, problem.Depot)
		if !out || !back {
			return fmt.Errorf("%w: customer %d unreachable from or to depot", ErrInfeasible, c.Node)
		}
	}
	return nil
}
