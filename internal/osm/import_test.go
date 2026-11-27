package osm

import (
	"strings"
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestLoadBuildsDirectedRoadGraphAndSkipsFootways(t *testing.T) {
	data := `<?xml version="1.0"?>
<osm version="0.6">
  <node id="1" lat="48.0" lon="2.0" />
  <node id="2" lat="48.0" lon="2.001" />
  <node id="3" lat="48.0" lon="2.002" />
  <node id="4" lat="48.0" lon="2.003" />
  <way id="10">
    <nd ref="1"/><nd ref="2"/><nd ref="3"/>
    <tag k="highway" v="residential"/>
    <tag k="oneway" v="-1"/>
  </way>
  <way id="11">
    <nd ref="3"/><nd ref="4"/>
    <tag k="highway" v="footway"/>
  </way>
</osm>`

	network, err := Load(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if network.HasNode(4) {
		t.Fatal("footway-only node should not be imported")
	}
	if edges, _ := network.Neighbors(3); len(edges) != 1 || edges[0].To != graph.NodeID(2) {
		t.Fatalf("expected reverse one-way edge 3->2, got %v", edges)
	}
	if edges, _ := network.Neighbors(2); len(edges) != 1 || edges[0].To != graph.NodeID(1) {
		t.Fatalf("expected reverse one-way edge 2->1, got %v", edges)
	}
	if edges, _ := network.Neighbors(1); len(edges) != 0 {
		t.Fatalf("expected no edge against oneway=-1, got %v", edges)
	}
	if edges, _ := network.Neighbors(2); edges[0].Weight < 70 || edges[0].Weight > 75 {
		t.Fatalf("expected geodesic distance around 74m, got %v", edges[0].Weight)
	}
}

func TestLoadRejectsMissingRoadNode(t *testing.T) {
	data := `<osm><node id="1" lat="0" lon="0"/><way id="2"><nd ref="1"/><nd ref="99"/><tag k="highway" v="primary"/></way></osm>`
	if _, err := Load(strings.NewReader(data)); err == nil {
		t.Fatal("expected an error for a road referencing a missing node")
	}
}
