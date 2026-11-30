package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Les chemins sont relatifs à la racine du dépôt.
func chdirRoot(t *testing.T) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(wd, "..", "..")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
}

func runCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

// Carte minuscule : 1 -> 2 à sens unique, 2 <-> 3.
const oneWayMap = `<?xml version="1.0"?>
<osm version="0.6">
  <node id="1" lat="45.000" lon="4.000"/>
  <node id="2" lat="45.001" lon="4.000"/>
  <node id="3" lat="45.002" lon="4.000"/>
  <way id="10"><nd ref="1"/><nd ref="2"/><tag k="highway" v="residential"/><tag k="oneway" v="yes"/></way>
  <way id="11"><nd ref="2"/><nd ref="3"/><tag k="highway" v="residential"/></way>
</osm>`

func writeOneWayMap(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "oneway.osm")
	if err := os.WriteFile(path, []byte(oneWayMap), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRouteDijkstraAndAStarAgree(t *testing.T) {
	chdirRoot(t)
	var distances []float64
	for _, algorithm := range []string{"dijkstra", "astar"} {
		stdout, stderr, code := runCLI(t, "route", "-map", "data/grid-10x10.osm", "-from", "1", "-to", "100", "-algorithm", algorithm, "-json")
		if code != 0 {
			t.Fatalf("%s: exit %d, %s", algorithm, code, stderr)
		}
		var output routeOutput
		if err := json.Unmarshal([]byte(stdout), &output); err != nil {
			t.Fatal(err)
		}
		if output.Status != "found" || output.Path[0] != 1 || output.Path[len(output.Path)-1] != 100 {
			t.Fatalf("%s: unexpected output %+v", algorithm, output)
		}
		distances = append(distances, output.Distance)
	}
	if diff := distances[0] - distances[1]; diff > 1e-6 || diff < -1e-6 {
		t.Fatalf("dijkstra %.3f != astar %.3f", distances[0], distances[1])
	}
}

func TestRouteSnapsCoordinates(t *testing.T) {
	chdirRoot(t)
	// Le nœud 1 de la grille est en 48.85,2.35.
	stdout, _, code := runCLI(t, "route", "-map", "data/grid-10x10.osm", "-from", "48.8501,2.3501", "-to", "100")
	if code != 0 || !strings.Contains(stdout, "node 1 (snapped") {
		t.Fatalf("exit %d, output:\n%s", code, stdout)
	}
}

func TestRouteReportsOneWayAsUnreachable(t *testing.T) {
	mapPath := writeOneWayMap(t)
	if _, stderr, code := runCLI(t, "route", "-map", mapPath, "-from", "1", "-to", "3"); code != 0 {
		t.Fatalf("1 -> 3 must exist: exit %d, %s", code, stderr)
	}
	stdout, _, code := runCLI(t, "route", "-map", mapPath, "-from", "3", "-to", "1")
	if code != 2 || !strings.Contains(stdout, "Status    : unreachable") {
		t.Fatalf("3 -> 1 goes against a one-way street: exit %d, output:\n%s", code, stdout)
	}
}

func TestTSPImprovesAndReachesExactOnSmallInstance(t *testing.T) {
	chdirRoot(t)
	read := func(args ...string) tspOutput {
		stdout, stderr, code := runCLI(t, append([]string{"tsp", "-instance", "data/instances/grid-small.json", "-json"}, args...)...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		var output tspOutput
		if err := json.Unmarshal([]byte(stdout), &output); err != nil {
			t.Fatal(err)
		}
		return output
	}
	improved := read("-improve", "2-opt+or-opt")
	exact := read("-algorithm", "exact")
	if improved.Status != "valid" || len(improved.Order) != 14 || improved.Order[0] != 56 || improved.Order[13] != 56 {
		t.Fatalf("unexpected tour %+v", improved)
	}
	if improved.Distance > improved.DistanceBefore || exact.Distance > improved.Distance+1e-9 {
		t.Fatalf("expected exact <= improved <= nearest neighbor, got %.1f, %.1f, %.1f", exact.Distance, improved.Distance, improved.DistanceBefore)
	}
}

func TestTSPWithExplicitStops(t *testing.T) {
	chdirRoot(t)
	stdout, stderr, code := runCLI(t, "tsp", "-map", "data/grid-10x10.osm", "-depot", "56", "-stops", "1,10,91,100", "-improve", "2-opt", "-json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var output tspOutput
	_ = json.Unmarshal([]byte(stdout), &output)
	if len(output.Clients) != 4 || output.Status != "valid" {
		t.Fatalf("unexpected output %+v", output)
	}
}

func TestTSPReportsImpossibleTour(t *testing.T) {
	// Depuis 3, on ne peut pas revenir au dépôt 1 (sens unique 1 -> 2).
	stdout, _, code := runCLI(t, "tsp", "-map", writeOneWayMap(t), "-depot", "1", "-stops", "3")
	if code != 2 || !strings.Contains(stdout, "no-tour") {
		t.Fatalf("exit %d, output:\n%s", code, stdout)
	}
}

func TestVRPFeasibleAndInfeasible(t *testing.T) {
	chdirRoot(t)
	stdout, stderr, code := runCLI(t, "vrp", "-instance", "data/instances/demo.json", "-json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var output vrpOutput
	_ = json.Unmarshal([]byte(stdout), &output)
	if output.Status != "feasible" || output.VehiclesUsed > 2 || output.TotalDemand != 16 {
		t.Fatalf("unexpected output %+v", output)
	}
	for _, route := range output.Routes {
		if route.Load > output.Capacity {
			t.Fatalf("route over capacity: %+v", route)
		}
	}

	stdout, _, code = runCLI(t, "vrp", "-instance", "data/instances/demo.json", "-vehicles", "1")
	if code != 2 || !strings.Contains(stdout, "infeasible") {
		t.Fatalf("1 vehicle of capacity 10 for 16 units must be infeasible: exit %d\n%s", code, stdout)
	}
}

func TestVRPExplicitCustomers(t *testing.T) {
	chdirRoot(t)
	stdout, stderr, code := runCLI(t, "vrp", "-map", "data/grid-10x10.osm", "-depot", "56",
		"-customers", "1:4,10:4,91:4,100:4", "-capacity", "8", "-vehicles", "2", "-improve", "local-search", "-json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var output vrpOutput
	_ = json.Unmarshal([]byte(stdout), &output)
	if output.VehiclesUsed != 2 || !reflect.DeepEqual(output.Demands, []int{4, 4, 4, 4}) {
		t.Fatalf("unexpected output %+v", output)
	}
}

func TestInvalidInputs(t *testing.T) {
	chdirRoot(t)
	cases := [][]string{
		{"nope"},
		{"route", "-map", "data/grid-10x10.osm", "-from", "1"},
		{"route", "-map", "data/grid-10x10.osm", "-from", "1", "-to", "999999"},
		{"route", "-map", "data/grid-10x10.osm", "-from", "1", "-to", "2", "-algorithm", "bfs"},
		{"route", "-map", "missing.osm", "-from", "1", "-to", "2"},
		{"tsp", "-map", "data/grid-10x10.osm", "-depot", "56", "-stops", "1,56"},
		{"tsp", "-map", "data/grid-10x10.osm", "-depot", "56", "-stops", "1", "-improve", "3-opt"},
		{"vrp", "-map", "data/grid-10x10.osm", "-depot", "56", "-customers", "1:2"},
		{"vrp", "-map", "data/grid-10x10.osm", "-depot", "56", "-customers", "1:x", "-capacity", "5"},
	}
	for _, args := range cases {
		if _, stderr, code := runCLI(t, args...); code != 1 || stderr == "" {
			t.Errorf("%v: expected exit 1 with a message, got %d (%q)", args, code, stderr)
		}
	}
}

func TestSplitPointList(t *testing.T) {
	cases := map[string][]string{
		"101,102,103":             {"101", "102", "103"},
		"101:5,102:3":             {"101:5", "102:3"},
		"45.76,4.83; 45.75,4.84":  {"45.76,4.83", "45.75,4.84"},
		"45.76,4.83":              {"45.76,4.83"},
		"101 102":                 {"101", "102"},
		"45.76,4.83:2;45.75,4.84": {"45.76,4.83:2", "45.75,4.84"},
	}
	for input, want := range cases {
		if got := splitPointList(input); !reflect.DeepEqual(got, want) {
			t.Errorf("splitPointList(%q) = %q, want %q", input, got, want)
		}
	}
}
