package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/osm"
)

// errUnreachable signale un résultat valide mais négatif (pas de chemin,
// tournée impossible, VRP irréalisable) : le résultat est affiché, puis la
// commande se termine avec un code de sortie non nul.
var errUnreachable = errors.New("no feasible solution")

// pointSpec est un point tel que saisi : un identifiant de nœud OSM ou des
// coordonnées "lat,lon" à rattacher au réseau.
type pointSpec struct {
	raw       string
	node      graph.NodeID
	latitude  float64
	longitude float64
	isCoord   bool
}

// resolvedPoint est un point rattaché à un nœud du graphe.
type resolvedPoint struct {
	Input       string       `json:"input"`
	Node        graph.NodeID `json:"node"`
	SnapMeters  float64      `json:"snap_m,omitempty"`
	Coordinates bool         `json:"from_coordinates,omitempty"`
}

func parsePoint(value string) (pointSpec, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return pointSpec{}, errors.New("empty point")
	}
	if lat, lon, isCoord := strings.Cut(value, ","); isCoord {
		latitude, err1 := strconv.ParseFloat(strings.TrimSpace(lat), 64)
		longitude, err2 := strconv.ParseFloat(strings.TrimSpace(lon), 64)
		if err1 != nil || err2 != nil {
			return pointSpec{}, fmt.Errorf("point %q: expected a node id or lat,lon", value)
		}
		return pointSpec{raw: value, latitude: latitude, longitude: longitude, isCoord: true}, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return pointSpec{}, fmt.Errorf("point %q: expected a node id or lat,lon", value)
	}
	return pointSpec{raw: value, node: graph.NodeID(id)}, nil
}

var idListPattern = regexp.MustCompile(`^[0-9,:\s]+$`)

// splitPointList découpe une liste de points. Les éléments sont séparés par
// ";" ou des espaces ; une liste ne contenant que des identifiants (et des
// demandes "id:demande") peut aussi être séparée par des virgules.
//
//	"101,102,103"               identifiants
//	"101:5,102:3"               identifiants avec demandes
//	"45.76,4.83; 45.75,4.84"    coordonnées
func splitPointList(value string) []string {
	separators := func(r rune) bool { return r == ';' || r == ' ' || r == '\t' || r == '\n' }
	if idListPattern.MatchString(value) && !strings.ContainsAny(strings.TrimSpace(value), " \t\n") {
		separators = func(r rune) bool { return r == ',' }
	}
	var items []string
	for _, item := range strings.FieldsFunc(value, separators) {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func parsePointList(value string) ([]pointSpec, error) {
	var points []pointSpec
	for _, item := range splitPointList(value) {
		point, err := parsePoint(item)
		if err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, nil
}

// parseCustomers lit "point:demande" ; sans demande, la demande vaut 1.
func parseCustomers(value string) ([]pointSpec, []int, error) {
	var points []pointSpec
	var demands []int
	for _, item := range splitPointList(value) {
		pointText, demandText := item, "1"
		if index := strings.LastIndex(item, ":"); index >= 0 {
			pointText, demandText = item[:index], item[index+1:]
		}
		point, err := parsePoint(pointText)
		if err != nil {
			return nil, nil, err
		}
		demand, err := strconv.Atoi(demandText)
		if err != nil || demand < 0 {
			return nil, nil, fmt.Errorf("customer %q: demand must be a non-negative integer", item)
		}
		points = append(points, point)
		demands = append(demands, demand)
	}
	return points, demands, nil
}

// resolve rattache un point au graphe : un identifiant doit exister, des
// coordonnées sont rattachées au nœud le plus proche (distance.Snap).
func resolve(network *graph.Graph, point pointSpec) (resolvedPoint, error) {
	if !point.isCoord {
		if !network.HasNode(point.node) {
			return resolvedPoint{}, fmt.Errorf("node %d is not a road node of this map", point.node)
		}
		return resolvedPoint{Input: point.raw, Node: point.node}, nil
	}
	node, meters, err := distance.Snap(network, point.latitude, point.longitude)
	if err != nil {
		return resolvedPoint{}, fmt.Errorf("point %q: %w", point.raw, err)
	}
	return resolvedPoint{Input: point.raw, Node: node, SnapMeters: meters, Coordinates: true}, nil
}

// resolveDistinct rattache le dépôt puis les clients et refuse les doublons
// (deux coordonnées rattachées au même nœud, client confondu avec le dépôt).
func resolveDistinct(network *graph.Graph, depot pointSpec, clients []pointSpec) (resolvedPoint, []resolvedPoint, error) {
	resolvedDepot, err := resolve(network, depot)
	if err != nil {
		return resolvedPoint{}, nil, fmt.Errorf("depot: %w", err)
	}
	seen := map[graph.NodeID]string{resolvedDepot.Node: "depot " + depot.raw}
	var resolved []resolvedPoint
	for _, client := range clients {
		point, err := resolve(network, client)
		if err != nil {
			return resolvedPoint{}, nil, err
		}
		if previous, duplicate := seen[point.Node]; duplicate {
			return resolvedPoint{}, nil, fmt.Errorf("point %q maps to node %d, already used by %s", client.raw, point.Node, previous)
		}
		seen[point.Node] = "point " + client.raw
		resolved = append(resolved, point)
	}
	return resolvedDepot, resolved, nil
}

func loadMap(path string) (*graph.Graph, time.Duration, error) {
	if path == "" {
		return nil, 0, errors.New("-map is required")
	}
	start := time.Now()
	network, err := osm.LoadFile(path)
	if err != nil {
		return nil, 0, err
	}
	return network, time.Since(start), nil
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1e3 }

// formatPath abrège un long chemin : les 5 premiers et les 5 derniers nœuds.
func formatPath(path []graph.NodeID, full bool) string {
	parts := make([]string, len(path))
	for i, id := range path {
		parts[i] = strconv.FormatInt(int64(id), 10)
	}
	if !full && len(parts) > 12 {
		parts = append(append(parts[:5:5], fmt.Sprintf("… (%d nodes) …", len(path)-10)), parts[len(parts)-5:]...)
	}
	return strings.Join(parts, " → ")
}

func describePoint(p resolvedPoint) string {
	if p.Coordinates {
		return fmt.Sprintf("%s → node %d (snapped %.0f m)", p.Input, p.Node, p.SnapMeters)
	}
	return fmt.Sprintf("node %d", p.Node)
}
