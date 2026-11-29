package evaluation

import (
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/tsp"
	"go-route-optimizer/internal/vrp"
)

// randomMatrix crée une matrice asymétrique complète sur les nœuds 1..n
// (le nœud 1 sert de dépôt).
func randomMatrix(t *testing.T, n int, seed int64) *distance.Matrix {
	t.Helper()
	random := rand.New(rand.NewSource(seed))
	ids := make([]graph.NodeID, n)
	values := make([][]float64, n)
	reachable := make([][]bool, n)
	for i := range n {
		ids[i] = graph.NodeID(i + 1)
		values[i] = make([]float64, n)
		reachable[i] = make([]bool, n)
		for j := range n {
			reachable[i][j] = true
			if i != j {
				values[i][j] = float64(1 + random.Intn(100))
			}
		}
	}
	matrix, err := distance.NewMatrix(ids, values, reachable)
	if err != nil {
		t.Fatal(err)
	}
	return matrix
}

// bruteForce énumère toutes les permutations des clients.
func bruteForce(matrix *distance.Matrix, depot graph.NodeID) float64 {
	var clients []graph.NodeID
	for _, id := range matrix.NodeIDs() {
		if id != depot {
			clients = append(clients, id)
		}
	}
	best := math.Inf(1)
	var permute func(k int)
	permute = func(k int) {
		if k == len(clients) {
			order := append(append([]graph.NodeID{depot}, clients...), depot)
			if cost, err := legsCost(matrix, order); err == nil {
				best = math.Min(best, cost)
			}
			return
		}
		for i := k; i < len(clients); i++ {
			clients[k], clients[i] = clients[i], clients[k]
			permute(k + 1)
			clients[k], clients[i] = clients[i], clients[k]
		}
	}
	permute(0)
	return best
}

func TestMedian(t *testing.T) {
	cases := []struct {
		in   []time.Duration
		want time.Duration
	}{
		{nil, 0},
		{[]time.Duration{5}, 5},
		{[]time.Duration{9, 1, 5}, 5},
		{[]time.Duration{4, 1, 3, 2}, 2}, // (2+3)/2 tronqué
	}
	for _, c := range cases {
		if got := Median(c.in); got != c.want {
			t.Errorf("Median(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	if _, err := Measure(0, func() error { return nil }); err == nil {
		t.Error("Measure must reject repeats < 1")
	}
}

func TestExactTSPMatchesBruteForce(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		n := 2 + int(seed%7) // 2 à 8 nœuds
		matrix := randomMatrix(t, n, seed)
		tour, err := ExactTSP(matrix, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckTour(matrix, 1, tour); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if want := bruteForce(matrix, 1); !sameDistance(tour.Distance, want) {
			t.Fatalf("seed %d, n=%d: exact=%v brute force=%v", seed, n, tour.Distance, want)
		}
	}
}

func TestExactTSPRejectsLargeInstances(t *testing.T) {
	matrix := randomMatrix(t, MaxExactClients+2, 1)
	if _, err := ExactTSP(matrix, 1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}

func TestExactTSPDetectsImpossibleTour(t *testing.T) {
	ids := []graph.NodeID{1, 2, 3}
	values := [][]float64{{0, 1, 0}, {0, 0, 1}, {0, 0, 0}}
	reachable := [][]bool{{true, true, false}, {false, true, true}, {false, false, true}} // pas de retour au dépôt
	matrix, err := distance.NewMatrix(ids, values, reachable)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExactTSP(matrix, 1); !errors.Is(err, tsp.ErrNoTour) {
		t.Fatalf("expected ErrNoTour, got %v", err)
	}
}

func TestCheckTourRejectsInvalidTours(t *testing.T) {
	matrix := randomMatrix(t, 4, 3)
	good, _ := ExactTSP(matrix, 1)
	if err := CheckTour(matrix, 1, good); err != nil {
		t.Fatal(err)
	}
	bad := []tsp.Tour{
		{Order: []graph.NodeID{1, 2, 2, 3, 1}, Distance: good.Distance},                  // doublon
		{Order: []graph.NodeID{1, 2, 3, 1}, Distance: good.Distance},                     // client manquant
		{Order: []graph.NodeID{2, 1, 3, 4, 2}, Distance: good.Distance},                  // ne part pas du dépôt
		{Order: append([]graph.NodeID(nil), good.Order...), Distance: good.Distance + 1}, // distance fausse
	}
	for _, tour := range bad {
		if err := CheckTour(matrix, 1, tour); !errors.Is(err, ErrInvalidSolution) {
			t.Errorf("tour %v accepted", tour)
		}
	}
}

func TestCompareTSPUsesExactReference(t *testing.T) {
	matrix := randomMatrix(t, 9, 7)
	rows, err := CompareTSP(matrix, 1, "random", 1, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("expected 4 heuristics + exact, got %d rows", len(rows))
	}
	for _, row := range rows {
		if !row.Valid || row.ReferenceKind != ReferenceExact || row.GapPercent < -1e-9 {
			t.Errorf("unexpected row %+v", row)
		}
	}

	// Au-delà de la limite : pas d'exact, référence = meilleure observée.
	rows, err = CompareTSP(matrix, 1, "random", 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	best := false
	for _, row := range rows {
		if row.ReferenceKind != ReferenceBestObserved || row.Method == "exact-held-karp" {
			t.Errorf("unexpected row %+v", row)
		}
		best = best || row.GapPercent == 0
	}
	if !best {
		t.Error("one method must have a zero gap to the best observed tour")
	}
}

func vrpFixture(t *testing.T) (*distance.Matrix, vrp.Problem) {
	matrix := randomMatrix(t, 9, 11)
	problem := vrp.Problem{Depot: 1, Vehicles: 3, Capacity: 10}
	for id := graph.NodeID(2); id <= 9; id++ {
		problem.Customers = append(problem.Customers, vrp.Customer{Node: id, Demand: 3})
	}
	return matrix, problem
}

func TestCompareVRP(t *testing.T) {
	matrix, problem := vrpFixture(t)
	rows, err := CompareVRP(matrix, problem, "random", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows", len(rows))
	}
	for _, row := range rows {
		if !row.Feasible || !row.Valid || row.MaxLoad > problem.Capacity || row.TotalDemand != 24 {
			t.Errorf("unexpected row %+v", row)
		}
	}
	if rows[1].Distance > rows[0].Distance+1e-9 {
		t.Errorf("local search made the solution worse: %v > %v", rows[1].Distance, rows[0].Distance)
	}

	// 24 unités, capacité 10 : il faut au moins 3 véhicules.
	problem.Vehicles = 2
	rows, err = CompareVRP(matrix, problem, "random", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Feasible || row.Valid {
			t.Errorf("2 vehicles must be infeasible, got %+v", row)
		}
	}
}

func TestCheckVRPRejectsViolations(t *testing.T) {
	matrix, problem := vrpFixture(t)
	solution, err := vrp.ClarkeWright(matrix, problem)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckVRP(matrix, problem, solution); err != nil {
		t.Fatal(err)
	}

	tight := problem
	tight.Capacity = 5
	if err := CheckVRP(matrix, tight, solution); !errors.Is(err, ErrInvalidSolution) {
		t.Error("capacity violation accepted")
	}
	missing := solution
	missing.Routes = solution.Routes[1:]
	if err := CheckVRP(matrix, problem, missing); !errors.Is(err, ErrInvalidSolution) {
		t.Error("missing customers accepted")
	}
}

// Test d'intégration : campagne complète sur la petite grille OSM du dépôt.
func TestRunOnGridMap(t *testing.T) {
	mapPath := filepath.Join("..", "..", "data", "grid-10x10.osm")
	config := Config{
		Maps: []string{mapPath}, Pairs: 5, ClientCounts: []int{5, 10}, Vehicles: []int{2, 3},
		MinDemand: 1, MaxDemand: 10, Repeats: 2, ExactLimit: 10, Seed: 1,
	}
	report, err := Run(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Maps) != 1 || report.Maps[0].Nodes != 100 {
		t.Fatalf("maps: %+v", report.Maps)
	}
	if len(report.ShortestPaths) != 10 || len(report.TSP) != 10 || len(report.VRP) != 8 {
		t.Fatalf("got %d paths, %d tsp, %d vrp rows", len(report.ShortestPaths), len(report.TSP), len(report.VRP))
	}
	for _, row := range report.TSP {
		if !row.Valid || row.ReferenceKind != ReferenceExact {
			t.Errorf("tsp row %+v", row)
		}
	}

	dir := t.TempDir()
	if err := report.WriteDir(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"maps.csv", "instances.csv", "shortest_paths.csv", "tsp.csv", "vrp.csv", "metadata.txt"} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(content) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	header, _ := os.ReadFile(filepath.Join(dir, "tsp.csv"))
	if !strings.HasPrefix(string(header), "map,clients,method,distance_m") {
		t.Errorf("unexpected tsp.csv header: %.60s", header)
	}
}
