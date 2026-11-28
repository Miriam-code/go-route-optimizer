package vrp

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

// euclideanMatrix construit une matrice symétrique à partir de points du plan.
// Le premier point est le dépôt (identifiant 0), les suivants ont les
// identifiants 1, 2, ...
func euclideanMatrix(t *testing.T, points [][2]float64) *distance.Matrix {
	t.Helper()
	size := len(points)
	ids := make([]graph.NodeID, size)
	values := make([][]float64, size)
	known := make([][]bool, size)
	for i := range points {
		ids[i] = graph.NodeID(i)
		values[i] = make([]float64, size)
		known[i] = make([]bool, size)
		for j := range points {
			values[i][j] = math.Hypot(points[i][0]-points[j][0], points[i][1]-points[j][1])
			known[i][j] = true
		}
	}
	matrix, err := distance.NewMatrix(ids, values, known)
	if err != nil {
		t.Fatal(err)
	}
	return matrix
}

func checkSolution(t *testing.T, matrix *distance.Matrix, problem Problem, solution Solution) {
	t.Helper()
	visited := make(map[graph.NodeID]int)
	total := 0.0
	for _, route := range solution.Routes {
		if len(route.Order) < 3 || route.Order[0] != problem.Depot || route.Order[len(route.Order)-1] != problem.Depot {
			t.Fatalf("route must start and end at depot: %v", route.Order)
		}
		load := 0
		for _, node := range route.Order[1 : len(route.Order)-1] {
			visited[node]++
			for _, customer := range problem.Customers {
				if customer.Node == node {
					load += customer.Demand
				}
			}
		}
		if load != route.Load || load > problem.Capacity {
			t.Fatalf("route %v: load %d (reported %d), capacity %d", route.Order, load, route.Load, problem.Capacity)
		}
		cost, err := RouteDistance(matrix, route.Order)
		if err != nil || math.Abs(cost-route.Distance) > 1e-9 {
			t.Fatalf("route %v: cost %v, reported %v (%v)", route.Order, cost, route.Distance, err)
		}
		total += cost
	}
	for _, customer := range problem.Customers {
		if visited[customer.Node] != 1 {
			t.Fatalf("customer %d visited %d times", customer.Node, visited[customer.Node])
		}
	}
	if len(visited) != len(problem.Customers) {
		t.Fatalf("unexpected nodes visited: %v", visited)
	}
	if math.Abs(total-solution.TotalDistance) > 1e-9 || solution.VehiclesUsed != len(solution.Routes) {
		t.Fatalf("totals mismatch: %+v", solution)
	}
}

func TestClarkeWrightMergesWhenCapacityAllows(t *testing.T) {
	// Deux grappes opposées : {1,2} à l'est, {3,4} à l'ouest.
	matrix := euclideanMatrix(t, [][2]float64{{0, 0}, {10, 1}, {10, -1}, {-10, 1}, {-10, -1}})
	problem := Problem{
		Depot:     0,
		Customers: []Customer{{1, 5}, {2, 5}, {3, 5}, {4, 5}},
		Vehicles:  2,
		Capacity:  10,
	}
	solution, err := ClarkeWright(matrix, problem)
	if err != nil {
		t.Fatal(err)
	}
	checkSolution(t, matrix, problem, solution)
	if solution.VehiclesUsed != 2 {
		t.Fatalf("expected 2 routes, got %+v", solution.Routes)
	}
	for _, route := range solution.Routes {
		east := route.Order[1] <= 2
		for _, node := range route.Order[1 : len(route.Order)-1] {
			if (node <= 2) != east {
				t.Fatalf("route mixes clusters: %v", route.Order)
			}
		}
	}
}

func TestClarkeWrightSingleRouteWithLargeCapacity(t *testing.T) {
	matrix := euclideanMatrix(t, [][2]float64{{0, 0}, {1, 0}, {2, 0}, {3, 0}})
	problem := Problem{Depot: 0, Customers: []Customer{{1, 1}, {2, 1}, {3, 1}}, Capacity: 100}
	solution, err := ClarkeWright(matrix, problem)
	if err != nil {
		t.Fatal(err)
	}
	checkSolution(t, matrix, problem, solution)
	if solution.VehiclesUsed != 1 || solution.TotalDistance != 6 {
		t.Fatalf("expected one route of length 6, got %+v", solution)
	}
}

func TestClarkeWrightRespectsDirectedDistances(t *testing.T) {
	// 0 -> 1 -> 2 -> 0 coûte 3 ; le sens inverse coûte 30.
	ids := []graph.NodeID{0, 1, 2}
	values := [][]float64{
		{0, 1, 10},
		{10, 0, 1},
		{1, 10, 0},
	}
	known := [][]bool{{true, true, true}, {true, true, true}, {true, true, true}}
	matrix, err := distance.NewMatrix(ids, values, known)
	if err != nil {
		t.Fatal(err)
	}
	problem := Problem{Depot: 0, Customers: []Customer{{1, 1}, {2, 1}}, Capacity: 10}
	solution, err := ClarkeWright(matrix, problem)
	if err != nil {
		t.Fatal(err)
	}
	checkSolution(t, matrix, problem, solution)
	if !reflect.DeepEqual(solution.Routes[0].Order, []graph.NodeID{0, 1, 2, 0}) || solution.TotalDistance != 3 {
		t.Fatalf("got %+v", solution)
	}
}

func TestClarkeWrightReportsInfeasibleInstances(t *testing.T) {
	matrix := euclideanMatrix(t, [][2]float64{{0, 0}, {1, 0}, {2, 0}, {3, 0}})
	customers := []Customer{{1, 6}, {2, 6}, {3, 6}}

	if _, err := ClarkeWright(matrix, Problem{Depot: 0, Customers: []Customer{{1, 11}}, Capacity: 10}); !errors.Is(err, ErrInfeasible) || !errors.Is(err, ErrDemandTooLarge) {
		t.Fatalf("expected demand too large, got %v", err)
	}
	if _, err := ClarkeWright(matrix, Problem{Depot: 0, Customers: customers, Vehicles: 1, Capacity: 10}); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("expected infeasible fleet, got %v", err)
	}
	solution, err := ClarkeWright(matrix, Problem{Depot: 0, Customers: customers, Vehicles: 3, Capacity: 10})
	if err != nil || solution.VehiclesUsed != 3 {
		t.Fatalf("expected 3 routes, got %+v (%v)", solution, err)
	}
}

func TestClarkeWrightReportsUnreachableCustomer(t *testing.T) {
	ids := []graph.NodeID{0, 1}
	values := [][]float64{{0, 1}, {0, 0}}
	known := [][]bool{{true, true}, {false, true}}
	matrix, err := distance.NewMatrix(ids, values, known)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ClarkeWright(matrix, Problem{Depot: 0, Customers: []Customer{{1, 1}}, Capacity: 5})
	if !errors.Is(err, ErrInfeasible) || !errors.Is(err, ErrUnreachable) {
		t.Fatalf("expected unreachable error, got %v", err)
	}
}

func TestClarkeWrightRejectsInvalidInput(t *testing.T) {
	matrix := euclideanMatrix(t, [][2]float64{{0, 0}, {1, 0}})
	cases := map[string]Problem{
		"zero capacity":     {Depot: 0, Customers: []Customer{{1, 1}}, Capacity: 0},
		"unknown depot":     {Depot: 9, Customers: []Customer{{1, 1}}, Capacity: 5},
		"unknown customer":  {Depot: 0, Customers: []Customer{{9, 1}}, Capacity: 5},
		"customer is depot": {Depot: 0, Customers: []Customer{{0, 1}}, Capacity: 5},
		"duplicate":         {Depot: 0, Customers: []Customer{{1, 1}, {1, 1}}, Capacity: 5},
		"negative demand":   {Depot: 0, Customers: []Customer{{1, -1}}, Capacity: 5},
	}
	for name, problem := range cases {
		if _, err := ClarkeWright(matrix, problem); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: expected invalid input, got %v", name, err)
		}
	}
	if _, err := ClarkeWright(nil, Problem{Capacity: 1}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("nil matrix: got %v", err)
	}
}

func TestClarkeWrightRandomInstancesAreValidAndBeatOneRoutePerCustomer(t *testing.T) {
	random := rand.New(rand.NewSource(2026))
	for trial := 0; trial < 50; trial++ {
		points := [][2]float64{{50, 50}}
		customers := []Customer{}
		for index := 1; index <= 25; index++ {
			points = append(points, [2]float64{random.Float64() * 100, random.Float64() * 100})
			customers = append(customers, Customer{Node: graph.NodeID(index), Demand: 1 + random.Intn(10)})
		}
		matrix := euclideanMatrix(t, points)
		problem := Problem{Depot: 0, Customers: customers, Capacity: 30}
		solution, err := ClarkeWright(matrix, problem)
		if err != nil {
			t.Fatal(err)
		}
		checkSolution(t, matrix, problem, solution)

		naive := 0.0
		for _, customer := range customers {
			out, _ := matrix.Distance(0, customer.Node)
			back, _ := matrix.Distance(customer.Node, 0)
			naive += out + back
		}
		if solution.TotalDistance > naive {
			t.Fatalf("trial %d: %v worse than naive %v", trial, solution.TotalDistance, naive)
		}
	}
}
