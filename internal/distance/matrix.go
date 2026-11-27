package distance

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
)

type Matrix struct {
	nodeIDs []graph.NodeID
	indices map[graph.NodeID]int
	values  [][]float64
	known   [][]bool
}

var ErrInvalidMatrix = errors.New("invalid distance matrix")

func NewMatrix(nodeIDs []graph.NodeID, values [][]float64, reachable [][]bool) (*Matrix, error) {
	size := len(nodeIDs)
	if len(values) != size || len(reachable) != size {
		return nil, ErrInvalidMatrix
	}
	matrix := &Matrix{
		nodeIDs: append([]graph.NodeID(nil), nodeIDs...),
		indices: make(map[graph.NodeID]int, size),
		values:  make([][]float64, size),
		known:   make([][]bool, size),
	}
	for index, id := range nodeIDs {
		if _, exists := matrix.indices[id]; exists {
			return nil, fmt.Errorf("%w: duplicate node %d", ErrInvalidMatrix, id)
		}
		if len(values[index]) != size || len(reachable[index]) != size {
			return nil, ErrInvalidMatrix
		}
		matrix.indices[id] = index
		matrix.values[index] = append([]float64(nil), values[index]...)
		matrix.known[index] = append([]bool(nil), reachable[index]...)
		for column, isReachable := range reachable[index] {
			if isReachable && (math.IsNaN(values[index][column]) || math.IsInf(values[index][column], 0) || values[index][column] < 0) {
				return nil, fmt.Errorf("%w: invalid distance at [%d][%d]", ErrInvalidMatrix, index, column)
			}
		}
		if !reachable[index][index] || values[index][index] != 0 {
			return nil, fmt.Errorf("%w: diagonal must be reachable and zero", ErrInvalidMatrix)
		}
	}
	return matrix, nil
}

func Compute(network *graph.Graph, nodeIDs []graph.NodeID) (*Matrix, error) {
	if network == nil {
		return nil, errors.New("graph is nil")
	}
	matrix := &Matrix{
		nodeIDs: append([]graph.NodeID(nil), nodeIDs...),
		indices: make(map[graph.NodeID]int, len(nodeIDs)),
		values:  make([][]float64, len(nodeIDs)),
		known:   make([][]bool, len(nodeIDs)),
	}
	for index, id := range nodeIDs {
		if !network.HasNode(id) {
			return nil, fmt.Errorf("matrix node %d: %w", id, graph.ErrNodeNotFound)
		}
		if _, exists := matrix.indices[id]; exists {
			return nil, fmt.Errorf("duplicate matrix node: %d", id)
		}
		matrix.indices[id] = index
		matrix.values[index] = make([]float64, len(nodeIDs))
		matrix.known[index] = make([]bool, len(nodeIDs))
	}

	for row, source := range nodeIDs {
		tree, err := shortestpath.Dijkstra(network, source)
		if err != nil {
			return nil, err
		}
		for column, target := range nodeIDs {
			if value, reachable := tree.Distances[target]; reachable {
				matrix.values[row][column] = value
				matrix.known[row][column] = true
			}
		}
	}
	return matrix, nil
}

func (matrix *Matrix) NodeIDs() []graph.NodeID {
	return append([]graph.NodeID(nil), matrix.nodeIDs...)
}

func (matrix *Matrix) Distance(from, to graph.NodeID) (float64, bool) {
	fromIndex, fromExists := matrix.indices[from]
	toIndex, toExists := matrix.indices[to]
	if !fromExists || !toExists || !matrix.known[fromIndex][toIndex] {
		return 0, false
	}
	return matrix.values[fromIndex][toIndex], true
}
