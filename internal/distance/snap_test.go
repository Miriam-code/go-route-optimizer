package distance

import (
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestSnapPicksNearestNode(t *testing.T) {
	network := graph.New()
	_ = network.AddNode(graph.Node{ID: 1, Latitude: 45.000, Longitude: 4.000})
	_ = network.AddNode(graph.Node{ID: 2, Latitude: 45.010, Longitude: 4.000})
	_ = network.AddNode(graph.Node{ID: 3, Latitude: 45.000, Longitude: 4.020})

	id, meters, err := Snap(network, 45.008, 4.001)
	if err != nil {
		t.Fatal(err)
	}
	if id != 2 {
		t.Fatalf("expected node 2, got %d", id)
	}
	// 0,002° de latitude ≈ 222 m, plus un petit écart en longitude.
	if meters < 200 || meters > 250 {
		t.Fatalf("unexpected snap distance %.1f m", meters)
	}
}

func TestSnapIsDeterministicOnTies(t *testing.T) {
	network := graph.New()
	_ = network.AddNode(graph.Node{ID: 7, Latitude: 45, Longitude: 4})
	_ = network.AddNode(graph.Node{ID: 5, Latitude: 45, Longitude: 4})
	if id, _, _ := Snap(network, 45, 4); id != 5 {
		t.Fatalf("expected smallest id 5 on a tie, got %d", id)
	}
}

func TestSnapRejectsInvalidInput(t *testing.T) {
	if _, _, err := Snap(nil, 45, 4); err == nil {
		t.Error("nil graph accepted")
	}
	if _, _, err := Snap(graph.New(), 45, 4); err == nil {
		t.Error("empty graph accepted")
	}
	network := graph.New()
	_ = network.AddNode(graph.Node{ID: 1})
	if _, _, err := Snap(network, 95, 4); err == nil {
		t.Error("latitude 95 accepted")
	}
}
