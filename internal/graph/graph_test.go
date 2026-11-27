package graph

import (
	"errors"
	"testing"
)

func TestGraphKeepsEdgesDirected(t *testing.T) {
	graph := New()
	for _, id := range []NodeID{1, 2} {
		if err := graph.AddNode(Node{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdge(1, 2, 12); err != nil {
		t.Fatal(err)
	}

	forward, exists := graph.Neighbors(1)
	if !exists || len(forward) != 1 || forward[0].To != 2 {
		t.Fatalf("expected one directed edge from 1 to 2, got %v", forward)
	}
	backward, exists := graph.Neighbors(2)
	if !exists || len(backward) != 0 {
		t.Fatalf("expected no implicit reverse edge, got %v", backward)
	}
}

func TestAddEdgeRejectsInvalidInput(t *testing.T) {
	graph := New()
	_ = graph.AddNode(Node{ID: 1})
	_ = graph.AddNode(Node{ID: 2})

	if err := graph.AddEdge(1, 2, -1); !errors.Is(err, ErrInvalidWeight) {
		t.Fatalf("expected invalid-weight error, got %v", err)
	}
	if err := graph.AddEdge(1, 3, 1); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("expected missing-node error, got %v", err)
	}
}
