package tsp

import (
	"errors"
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
