package evaluation

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/tsp"
	"go-route-optimizer/internal/vrp"
)

// VRPRow est le résultat d'une méthode sur une configuration VRP.
type VRPRow struct {
	Map          string
	Clients      int
	Vehicles     int
	Capacity     int
	TotalDemand  int
	Method       string
	Distance     float64 // mètres, toutes tournées
	Baseline     float64 // un aller-retour par client (point de départ de Clarke & Wright)
	SavingsPct   float64 // gain par rapport à Baseline
	VehiclesUsed int
	MaxLoad      int
	Feasible     bool // nombre de véhicules disponible suffisant
	Valid        bool // contraintes vérifiées indépendamment
	Time         time.Duration
}

func (VRPRow) header() []string {
	return []string{"map", "clients", "vehicles", "capacity", "total_demand", "method", "distance_m", "baseline_m",
		"savings_percent", "vehicles_used", "max_load", "feasible", "valid", "median_time_us"}
}

func (r VRPRow) record() []string {
	return []string{r.Map, itoa(r.Clients), itoa(r.Vehicles), itoa(r.Capacity), itoa(r.TotalDemand), r.Method,
		ftoa(r.Distance), ftoa(r.Baseline), ftoa(r.SavingsPct), itoa(r.VehiclesUsed), itoa(r.MaxLoad),
		strconv.FormatBool(r.Feasible), strconv.FormatBool(r.Valid), ftoa(micros(r.Time))}
}

// ImproveRoutes applique 2-opt puis Or-opt à chaque tournée séparément. Les
// clients ne changent pas de véhicule, donc les charges restent valides.
func ImproveRoutes(matrix *distance.Matrix, solution vrp.Solution) (vrp.Solution, error) {
	improved := vrp.Solution{VehiclesUsed: solution.VehiclesUsed}
	for _, route := range solution.Routes {
		nodes := route.Order[:len(route.Order)-1] // dépôt puis clients, sans le retour
		sub, err := subMatrix(matrix, nodes)
		if err != nil {
			return vrp.Solution{}, err
		}
		tour := tsp.Tour{Order: append([]graph.NodeID(nil), route.Order...), Distance: route.Distance}
		if tour, err = tsp.TwoOpt(sub, tour); err != nil {
			return vrp.Solution{}, err
		}
		if tour, err = tsp.OrOpt(sub, tour); err != nil {
			return vrp.Solution{}, err
		}
		improved.Routes = append(improved.Routes, vrp.Route{Order: tour.Order, Load: route.Load, Distance: tour.Distance})
		improved.TotalDistance += tour.Distance
	}
	return improved, nil
}

// subMatrix extrait la matrice restreinte aux nœuds d'une tournée.
func subMatrix(matrix *distance.Matrix, nodes []graph.NodeID) (*distance.Matrix, error) {
	values := make([][]float64, len(nodes))
	reachable := make([][]bool, len(nodes))
	for i, from := range nodes {
		values[i] = make([]float64, len(nodes))
		reachable[i] = make([]bool, len(nodes))
		for j, to := range nodes {
			values[i][j], reachable[i][j] = matrix.Distance(from, to)
		}
	}
	return distance.NewMatrix(nodes, values, reachable)
}

// CompareVRP lance Clarke & Wright, avec et sans amélioration locale des
// tournées. Une instance irréalisable (trop peu de véhicules) n'est pas une
// erreur : elle est signalée par Feasible=false.
func CompareVRP(matrix *distance.Matrix, problem vrp.Problem, mapName string, repeats int) ([]VRPRow, error) {
	methods := []struct {
		name string
		run  func() (vrp.Solution, error)
	}{
		{"clarke-wright", func() (vrp.Solution, error) { return vrp.ClarkeWright(matrix, problem) }},
		{"clarke-wright+local-search", func() (vrp.Solution, error) {
			solution, err := vrp.ClarkeWright(matrix, problem)
			if err != nil && !errors.Is(err, vrp.ErrInfeasible) {
				return solution, err
			}
			improved, improveErr := ImproveRoutes(matrix, solution)
			if improveErr != nil {
				return vrp.Solution{}, improveErr
			}
			return improved, err
		}},
	}

	baseline, totalDemand := 0.0, 0
	for _, c := range problem.Customers {
		out, _ := matrix.Distance(problem.Depot, c.Node)
		back, _ := matrix.Distance(c.Node, problem.Depot)
		baseline += out + back
		totalDemand += c.Demand
	}

	var rows []VRPRow
	for _, method := range methods {
		var solution vrp.Solution
		feasible := true
		elapsed, err := Measure(repeats, func() error {
			var err error
			solution, err = method.run()
			if errors.Is(err, vrp.ErrInfeasible) {
				feasible = false
				return nil
			}
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method.name, err)
		}
		row := VRPRow{
			Map: mapName, Clients: len(problem.Customers), Vehicles: problem.Vehicles, Capacity: problem.Capacity,
			TotalDemand: totalDemand, Method: method.name, Distance: solution.TotalDistance, Baseline: baseline,
			VehiclesUsed: solution.VehiclesUsed, Feasible: feasible, Time: elapsed,
		}
		for _, route := range solution.Routes {
			row.MaxLoad = max(row.MaxLoad, route.Load)
		}
		if baseline > 0 {
			row.SavingsPct = (baseline - solution.TotalDistance) / baseline * 100
		}
		row.Valid = feasible && CheckVRP(matrix, problem, solution) == nil
		rows = append(rows, row)
	}
	return rows, nil
}
