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

// planMatrix crée une matrice à partir de points du plan.
// Le point 0 est le dépôt.
func planMatrix(t *testing.T, points [][2]float64) *distance.Matrix {
	n := len(points)
	ids := make([]graph.NodeID, n)
	values := make([][]float64, n)
	known := make([][]bool, n)
	for i := range points {
		ids[i] = graph.NodeID(i)
		values[i] = make([]float64, n)
		known[i] = make([]bool, n)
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

// checkSolution vérifie que chaque client est servi une fois et que la
// capacité est respectée.
func checkSolution(t *testing.T, problem Problem, solution Solution) {
	t.Helper()
	demand := map[graph.NodeID]int{}
	for _, c := range problem.Customers {
		demand[c.Node] = c.Demand
	}
	visited := map[graph.NodeID]int{}
	for _, route := range solution.Routes {
		if route.Order[0] != problem.Depot || route.Order[len(route.Order)-1] != problem.Depot {
			t.Fatalf("route must start and end at depot: %v", route.Order)
		}
		load := 0
		for _, node := range route.Order[1 : len(route.Order)-1] {
			visited[node]++
			load += demand[node]
		}
		if load > problem.Capacity {
			t.Fatalf("route %v overloaded: %d", route.Order, load)
		}
	}
	for _, c := range problem.Customers {
		if visited[c.Node] != 1 {
			t.Fatalf("customer %d visited %d times", c.Node, visited[c.Node])
		}
	}
}

func TestTwoClustersGiveTwoRoutes(t *testing.T) {
	// Clients 1 et 2 à l'est, 3 et 4 à l'ouest.
	matrix := planMatrix(t, [][2]float64{{0, 0}, {10, 1}, {10, -1}, {-10, 1}, {-10, -1}})
	problem := Problem{Depot: 0, Customers: []Customer{{1, 5}, {2, 5}, {3, 5}, {4, 5}}, Vehicles: 2, Capacity: 10}
	solution, err := ClarkeWright(matrix, problem)
	if err != nil {
		t.Fatal(err)
	}
	checkSolution(t, problem, solution)
	if solution.VehiclesUsed != 2 {
		t.Fatalf("expected 2 routes, got %v", solution.Routes)
	}
}

func TestOneRouteWhenCapacityIsLarge(t *testing.T) {
	matrix := planMatrix(t, [][2]float64{{0, 0}, {1, 0}, {2, 0}, {3, 0}})
	problem := Problem{Depot: 0, Customers: []Customer{{1, 1}, {2, 1}, {3, 1}}, Capacity: 100}
	solution, _ := ClarkeWright(matrix, problem)
	if solution.VehiclesUsed != 1 || solution.TotalDistance != 6 {
		t.Fatalf("expected one route of length 6, got %+v", solution)
	}
}

func TestOneWayDistances(t *testing.T) {
	// 0 -> 1 -> 2 -> 0 coûte 3, le sens inverse coûte 30.
	values := [][]float64{{0, 1, 10}, {10, 0, 1}, {1, 10, 0}}
	known := [][]bool{{true, true, true}, {true, true, true}, {true, true, true}}
	matrix, _ := distance.NewMatrix([]graph.NodeID{0, 1, 2}, values, known)
	problem := Problem{Depot: 0, Customers: []Customer{{1, 1}, {2, 1}}, Capacity: 10}
	solution, _ := ClarkeWright(matrix, problem)
	if !reflect.DeepEqual(solution.Routes[0].Order, []graph.NodeID{0, 1, 2, 0}) {
		t.Fatalf("got %v", solution.Routes[0].Order)
	}
}

func TestInfeasibleInstances(t *testing.T) {
	matrix := planMatrix(t, [][2]float64{{0, 0}, {1, 0}, {2, 0}, {3, 0}})
	tooBig := Problem{Depot: 0, Customers: []Customer{{1, 11}}, Capacity: 10}
	if _, err := ClarkeWright(matrix, tooBig); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("demand > capacity: got %v", err)
	}
	notEnoughVehicles := Problem{Depot: 0, Customers: []Customer{{1, 6}, {2, 6}, {3, 6}}, Vehicles: 2, Capacity: 10}
	if _, err := ClarkeWright(matrix, notEnoughVehicles); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("not enough vehicles: got %v", err)
	}
	duplicate := Problem{Depot: 0, Customers: []Customer{{1, 1}, {1, 1}}, Capacity: 10}
	if _, err := ClarkeWright(matrix, duplicate); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate customer: got %v", err)
	}
}

func TestRandomInstances(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	for trial := 0; trial < 20; trial++ {
		points := [][2]float64{{50, 50}}
		var customers []Customer
		for i := 1; i <= 25; i++ {
			points = append(points, [2]float64{random.Float64() * 100, random.Float64() * 100})
			customers = append(customers, Customer{graph.NodeID(i), 1 + random.Intn(10)})
		}
		problem := Problem{Depot: 0, Customers: customers, Capacity: 30}
		solution, err := ClarkeWright(planMatrix(t, points), problem)
		if err != nil {
			t.Fatal(err)
		}
		checkSolution(t, problem, solution)
	}
}
