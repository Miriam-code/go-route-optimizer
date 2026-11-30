package osm

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// Une route traverse la zone et en sort ; un bâtiment et un chemin piéton
// doivent être ignorés.
const extractSource = `<?xml version="1.0"?>
<osm version="0.6">
  <node id="1" lat="45.000" lon="4.000"/>
  <node id="2" lat="45.001" lon="4.001"/>
  <node id="3" lat="45.002" lon="4.002"/>
  <node id="4" lat="46.000" lon="4.003"/>
  <node id="5" lat="45.003" lon="4.004"/>
  <node id="6" lat="45.004" lon="4.005"/>
  <node id="7" lat="45.001" lon="4.002"/>
  <way id="10">
    <nd ref="1"/><nd ref="2"/><nd ref="3"/><nd ref="4"/><nd ref="5"/><nd ref="6"/>
    <tag k="highway" v="residential"/>
    <tag k="name" v="Rue &amp; Quai"/>
    <tag k="oneway" v="yes"/>
  </way>
  <way id="11">
    <nd ref="2"/><nd ref="7"/>
    <tag k="highway" v="footway"/>
  </way>
  <way id="12">
    <nd ref="1"/><nd ref="7"/><nd ref="2"/>
    <tag k="building" v="yes"/>
  </way>
</osm>`

func TestExtractClipsRoadsToBox(t *testing.T) {
	var out bytes.Buffer
	box := BBox{South: 44.9, West: 3.9, North: 45.5, East: 4.5}
	stats, err := Extract(strings.NewReader(extractSource), &out, box)
	if err != nil {
		t.Fatal(err)
	}
	// Le nœud 4 est hors zone : la route 10 est coupée en 1-2-3 et 5-6.
	if stats.NodesRead != 7 || stats.WaysRead != 3 || stats.Ways != 2 || stats.Nodes != 5 {
		t.Fatalf("unexpected stats %+v", stats)
	}

	network, err := Load(&out)
	if err != nil {
		t.Fatalf("extract output must be loadable: %v", err)
	}
	if len(network.NodeIDs()) != 5 {
		t.Fatalf("expected 5 nodes, got %d", len(network.NodeIDs()))
	}
	// Le sens unique est conservé : 1 -> 2 existe, 2 -> 1 non.
	edges, _ := network.Neighbors(1)
	if len(edges) != 1 || edges[0].To != 2 {
		t.Fatalf("expected one-way 1->2, got %+v", edges)
	}
	if back, _ := network.Neighbors(2); len(back) != 1 || back[0].To != 3 {
		t.Fatalf("expected only 2->3 from node 2, got %+v", back)
	}
	if network.HasNode(7) {
		t.Fatal("node 7 is only used by a footway and a building")
	}
}

func TestExtractRejectsBadInput(t *testing.T) {
	var out bytes.Buffer
	if _, err := Extract(strings.NewReader(extractSource), &out, BBox{South: 46, West: 4, North: 45, East: 5}); err == nil {
		t.Fatal("expected an error for an inverted box")
	}
	empty := BBox{South: 10, West: 10, North: 11, East: 11}
	if _, err := Extract(strings.NewReader(extractSource), &out, empty); !errors.Is(err, ErrNoRoutableRoads) {
		t.Fatalf("expected ErrNoRoutableRoads, got %v", err)
	}
}
