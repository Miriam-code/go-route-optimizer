package graph

import (
	"errors"
	"fmt"
	"math"
)

type NodeID int64

type Node struct {
	ID        NodeID
	Latitude  float64
	Longitude float64
}

type Edge struct {
	To     NodeID
	Weight float64
}

type Graph struct {
	nodes map[NodeID]Node
	adj   map[NodeID][]Edge
}

var (
	ErrNodeNotFound  = errors.New("node not found")
	ErrDuplicateNode = errors.New("node already exists")
	ErrInvalidWeight = errors.New("edge weight must be finite and non-negative")
)

func New() *Graph {
	return &Graph{
		nodes: make(map[NodeID]Node),
		adj:   make(map[NodeID][]Edge),
	}
}

func (g *Graph) AddNode(node Node) error {
	if _, exists := g.nodes[node.ID]; exists {
		return fmt.Errorf("%w: %d", ErrDuplicateNode, node.ID)
	}
	g.nodes[node.ID] = node
	g.adj[node.ID] = nil
	return nil
}

func (g *Graph) AddEdge(from, to NodeID, weight float64) error {
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 {
		return ErrInvalidWeight
	}
	if _, exists := g.nodes[from]; !exists {
		return fmt.Errorf("edge source %d: %w", from, ErrNodeNotFound)
	}
	if _, exists := g.nodes[to]; !exists {
		return fmt.Errorf("edge destination %d: %w", to, ErrNodeNotFound)
	}
	g.adj[from] = append(g.adj[from], Edge{To: to, Weight: weight})
	return nil
}

func (g *Graph) HasNode(id NodeID) bool {
	_, exists := g.nodes[id]
	return exists
}

func (g *Graph) Node(id NodeID) (Node, bool) {
	node, exists := g.nodes[id]
	return node, exists
}

func (g *Graph) Neighbors(id NodeID) ([]Edge, bool) {
	edges, exists := g.adj[id]
	if !exists {
		return nil, false
	}
	return append([]Edge(nil), edges...), true
}

func (g *Graph) NodeIDs() []NodeID {
	ids := make([]NodeID, 0, len(g.nodes))
	for id := range g.nodes {
		ids = append(ids, id)
	}
	return ids
}
