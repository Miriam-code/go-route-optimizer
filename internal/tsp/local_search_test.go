package tsp

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
)

type directedPair struct {
	from graph.NodeID
	to   graph.NodeID
}

func matrixWithOverrides(t *testing.T, ids []graph.NodeID, overrides map[directedPair]float64) *distance.Matrix {
	t.Helper()
	values := make([][]float64, len(ids))
	reachable := make([][]bool, len(ids))
	indices := make(map[graph.NodeID]int, len(ids))
	for index, id := range ids {
		indices[id] = index
		values[index] = make([]float64, len(ids))
		reachable[index] = make([]bool, len(ids))
		for column := range ids {
			values[index][column] = 100
			reachable[index][column] = true
		}
		values[index][index] = 0
	}
	for pair, value := range overrides {
		values[indices[pair.from]][indices[pair.to]] = value
	}
	matrix, err := distance.NewMatrix(ids, values, reachable)
	if err != nil {
		t.Fatal(err)
	}
	return matrix
}

func TestTwoOptUsesDirectedReverseSegmentCosts(t *testing.T) {
	ids := []graph.NodeID{1, 2, 3, 4}
	matrix := matrixWithOverrides(t, ids, map[directedPair]float64{
		{1, 2}: 10, {2, 3}: 10, {3, 4}: 10, {4, 1}: 10,
		{1, 3}: 1, {3, 2}: 1, {2, 4}: 1,
	})

	result, err := TwoOpt(matrix, Tour{Order: []graph.NodeID{1, 2, 3, 4, 1}, Distance: 40})
	if err != nil {
		t.Fatal(err)
	}
	if result.Distance >= 40 || result.Order[0] != 1 || result.Order[len(result.Order)-1] != 1 {
		t.Fatalf("expected a shorter closed tour, got %+v", result)
	}
	if !reflect.DeepEqual(result.Order, []graph.NodeID{1, 3, 2, 4, 1}) || result.Distance != 13 {
		t.Fatalf("unexpected directed 2-opt result: %+v", result)
	}
}

func TestOrOptRelocatesAChainWithoutReversingIt(t *testing.T) {
	ids := []graph.NodeID{1, 2, 3, 4, 5}
	matrix := matrixWithOverrides(t, ids, map[directedPair]float64{
		{1, 2}: 10, {2, 3}: 1, {3, 4}: 10, {4, 5}: 10, {5, 1}: 10,
		{1, 4}: 1, {4, 2}: 1, {3, 5}: 1,
	})

	result, err := OrOpt(matrix, Tour{Order: []graph.NodeID{1, 2, 3, 4, 5, 1}, Distance: 41})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Order, []graph.NodeID{1, 4, 2, 3, 5, 1}) || result.Distance != 14 {
		t.Fatalf("expected chain 2,3 to move after 4 without reversing, got %+v", result)
	}
}

func TestTwoOptRejectsNonClosedTour(t *testing.T) {
	matrix := matrixWithOverrides(t, []graph.NodeID{1, 2}, nil)
	if _, err := TwoOpt(matrix, Tour{Order: []graph.NodeID{1, 2}}); err == nil {
		t.Fatal("expected an error for an open tour")
	}
}

func TestOrOptRejectsTourMissingMatrixNode(t *testing.T) {
	matrix := matrixWithOverrides(t, []graph.NodeID{1, 2, 3}, nil)
	_, err := OrOpt(matrix, Tour{Order: []graph.NodeID{1, 2, 1}})
	if !errors.Is(err, ErrInvalidTour) {
		t.Fatalf("expected invalid-tour error, got %v", err)
	}
}

// Cas symétrique : la tournée 1-4-5-3-2-1 se croise ; un seul mouvement 2-opt
// (inverser 4,5,3) donne l'optimum 1-3-5-4-2-1. Avant la correction, le coût
// du segment inversé était ajouté sans retirer celui du segment d'origine,
// et ce mouvement était rejeté.
func TestTwoOptUncrossesSymmetricTour(t *testing.T) {
	points := [][2]float64{{0, 0}, {0, 1}, {2, 0}, {2, 1}, {4, 0.5}}
	matrix := euclideanMatrix(t, points)
	crossed := []graph.NodeID{1, 4, 5, 3, 2, 1}
	cost, _ := routeCost(matrix, crossed)

	result, err := TwoOpt(matrix, Tour{Order: crossed, Distance: cost})
	if err != nil {
		t.Fatal(err)
	}
	want := []graph.NodeID{1, 3, 5, 4, 2, 1}
	wantCost, _ := routeCost(matrix, want)
	if !reflect.DeepEqual(result.Order, want) || math.Abs(result.Distance-wantCost) > 1e-9 {
		t.Fatalf("expected %v (%.3f), got %v (%.3f)", want, wantCost, result.Order, result.Distance)
	}
}

// Propriété : après TwoOpt, aucune inversion de segment ne réduit le coût
// (coûts recalculés entièrement, sans formule incrémentale).
func TestTwoOptReachesLocalOptimum(t *testing.T) {
	random := rand.New(rand.NewSource(42))
	for trial := 0; trial < 40; trial++ {
		size := 4 + random.Intn(9)
		var matrix *distance.Matrix
		if trial%2 == 0 {
			points := make([][2]float64, size)
			for i := range points {
				points[i] = [2]float64{random.Float64() * 100, random.Float64() * 100}
			}
			matrix = euclideanMatrix(t, points)
		} else {
			matrix = asymmetricMatrix(t, size, random)
		}
		initial, err := NearestNeighbor(matrix, 1)
		if err != nil {
			t.Fatal(err)
		}
		result, err := TwoOpt(matrix, initial)
		if err != nil {
			t.Fatal(err)
		}
		if result.Distance > initial.Distance+1e-9 {
			t.Fatalf("trial %d: 2-opt worsened the tour", trial)
		}
		order := result.Order
		for left := 0; left+2 < len(order); left++ {
			for right := left + 2; right < len(order)-1; right++ {
				candidate := append([]graph.NodeID(nil), order...)
				for i, j := left+1, right; i < j; i, j = i+1, j-1 {
					candidate[i], candidate[j] = candidate[j], candidate[i]
				}
				cost, _ := routeCost(matrix, candidate)
				if cost < result.Distance-1e-6 {
					t.Fatalf("trial %d: reversing [%d..%d] gives %.3f < %.3f", trial, left+1, right, cost, result.Distance)
				}
			}
		}
	}
}

func euclideanMatrix(t *testing.T, points [][2]float64) *distance.Matrix {
	t.Helper()
	ids := make([]graph.NodeID, len(points))
	values := make([][]float64, len(points))
	reachable := make([][]bool, len(points))
	for i := range points {
		ids[i] = graph.NodeID(i + 1)
		values[i] = make([]float64, len(points))
		reachable[i] = make([]bool, len(points))
		for j := range points {
			reachable[i][j] = true
			values[i][j] = math.Hypot(points[i][0]-points[j][0], points[i][1]-points[j][1])
		}
	}
	matrix, err := distance.NewMatrix(ids, values, reachable)
	if err != nil {
		t.Fatal(err)
	}
	return matrix
}

func asymmetricMatrix(t *testing.T, size int, random *rand.Rand) *distance.Matrix {
	t.Helper()
	ids := make([]graph.NodeID, size)
	values := make([][]float64, size)
	reachable := make([][]bool, size)
	for i := range size {
		ids[i] = graph.NodeID(i + 1)
		values[i] = make([]float64, size)
		reachable[i] = make([]bool, size)
		for j := range size {
			reachable[i][j] = true
			if i != j {
				values[i][j] = 1 + random.Float64()*99
			}
		}
	}
	matrix, err := distance.NewMatrix(ids, values, reachable)
	if err != nil {
		t.Fatal(err)
	}
	return matrix
}
