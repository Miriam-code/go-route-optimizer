package osm

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"go-route-optimizer/internal/graph"
)

const earthRadiusMeters = 6371008.8

var ErrNoRoutableRoads = errors.New("OSM document contains no routable road segments")

type nodeElement struct {
	ID        int64   `xml:"id,attr"`
	Latitude  float64 `xml:"lat,attr"`
	Longitude float64 `xml:"lon,attr"`
}

type wayNode struct {
	Reference int64 `xml:"ref,attr"`
}

type tagElement struct {
	Key   string `xml:"k,attr"`
	Value string `xml:"v,attr"`
}

type wayElement struct {
	ID    int64        `xml:"id,attr"`
	Nodes []wayNode    `xml:"nd"`
	Tags  []tagElement `xml:"tag"`
}

type coordinate struct {
	latitude  float64
	longitude float64
}

type roadWay struct {
	id   int64
	refs []int64
	tags map[string]string
}

func LoadFile(path string) (*graph.Graph, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open OSM file: %w", err)
	}
	defer file.Close()
	return Load(file)
}

// Load imports OSM XML. OSM PBF is not supported by this importer.
func Load(reader io.Reader) (*graph.Graph, error) {
	decoder := xml.NewDecoder(reader)
	coordinates := make(map[int64]coordinate)
	ways := make([]roadWay, 0)

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode OSM XML: %w", err)
		}
		start, isStart := token.(xml.StartElement)
		if !isStart {
			continue
		}

		switch start.Name.Local {
		case "osm":
			continue
		case "node":
			var element nodeElement
			if err := decoder.DecodeElement(&element, &start); err != nil {
				return nil, fmt.Errorf("decode OSM node: %w", err)
			}
			if _, exists := coordinates[element.ID]; exists {
				return nil, fmt.Errorf("duplicate OSM node ID %d", element.ID)
			}
			coordinates[element.ID] = coordinate{latitude: element.Latitude, longitude: element.Longitude}
		case "way":
			var element wayElement
			if err := decoder.DecodeElement(&element, &start); err != nil {
				return nil, fmt.Errorf("decode OSM way: %w", err)
			}
			tags := make(map[string]string, len(element.Tags))
			for _, tag := range element.Tags {
				tags[tag.Key] = tag.Value
			}
			if isVehicleRoad(tags) {
				refs := make([]int64, len(element.Nodes))
				for index, node := range element.Nodes {
					refs[index] = node.Reference
				}
				ways = append(ways, roadWay{id: element.ID, refs: refs, tags: tags})
			}
		default:
			if err := decoder.Skip(); err != nil {
				return nil, fmt.Errorf("skip OSM element %q: %w", start.Name.Local, err)
			}
		}
	}

	network := graph.New()
	edgeCount := 0
	for _, way := range ways {
		for index := 0; index+1 < len(way.refs); index++ {
			fromID, toID := graph.NodeID(way.refs[index]), graph.NodeID(way.refs[index+1])
			fromCoordinate, fromExists := coordinates[int64(fromID)]
			toCoordinate, toExists := coordinates[int64(toID)]
			if !fromExists || !toExists {
				missingID := way.refs[index]
				if fromExists {
					missingID = way.refs[index+1]
				}
				return nil, fmt.Errorf("OSM way %d references missing node %d", way.id, missingID)
			}
			if err := validateCoordinate(fromCoordinate); err != nil {
				return nil, fmt.Errorf("OSM node %d: %w", fromID, err)
			}
			if err := validateCoordinate(toCoordinate); err != nil {
				return nil, fmt.Errorf("OSM node %d: %w", toID, err)
			}
			if !network.HasNode(fromID) {
				if err := network.AddNode(graph.Node{ID: fromID, Latitude: fromCoordinate.latitude, Longitude: fromCoordinate.longitude}); err != nil {
					return nil, err
				}
			}
			if !network.HasNode(toID) {
				if err := network.AddNode(graph.Node{ID: toID, Latitude: toCoordinate.latitude, Longitude: toCoordinate.longitude}); err != nil {
					return nil, err
				}
			}

			weight := distanceMeters(fromCoordinate, toCoordinate)
			oneWay := wayOneWay(way.tags)
			if oneWay == -1 {
				if err := network.AddEdge(toID, fromID, weight); err != nil {
					return nil, err
				}
				edgeCount++
				continue
			}
			if err := network.AddEdge(fromID, toID, weight); err != nil {
				return nil, err
			}
			edgeCount++
			if oneWay == 0 {
				if err := network.AddEdge(toID, fromID, weight); err != nil {
					return nil, err
				}
				edgeCount++
			}
		}
	}
	if edgeCount == 0 {
		return nil, ErrNoRoutableRoads
	}
	return network, nil
}

func isVehicleRoad(tags map[string]string) bool {
	highway := strings.ToLower(strings.TrimSpace(tags["highway"]))
	allowed := map[string]bool{
		"motorway": true, "motorway_link": true,
		"trunk": true, "trunk_link": true,
		"primary": true, "primary_link": true,
		"secondary": true, "secondary_link": true,
		"tertiary": true, "tertiary_link": true,
		"unclassified": true, "residential": true,
		"living_street": true, "service": true, "road": true,
	}
	if !allowed[highway] {
		return false
	}
	for _, key := range []string{"access", "vehicle", "motor_vehicle", "motorcar"} {
		value := strings.ToLower(strings.TrimSpace(tags[key]))
		if value == "no" || value == "private" {
			return false
		}
	}
	return true
}

// wayOneWay returns 1 for forward, -1 for reverse, and 0 for both directions.
func wayOneWay(tags map[string]string) int {
	value := strings.ToLower(strings.TrimSpace(tags["oneway"]))
	switch value {
	case "yes", "true", "1":
		return 1
	case "-1":
		return -1
	case "no", "false", "0":
		return 0
	default:
		if strings.EqualFold(tags["junction"], "roundabout") {
			return 1
		}
		return 0
	}
}

func validateCoordinate(point coordinate) error {
	if math.IsNaN(point.latitude) || math.IsInf(point.latitude, 0) || point.latitude < -90 || point.latitude > 90 {
		return fmt.Errorf("invalid latitude %v", point.latitude)
	}
	if math.IsNaN(point.longitude) || math.IsInf(point.longitude, 0) || point.longitude < -180 || point.longitude > 180 {
		return fmt.Errorf("invalid longitude %v", point.longitude)
	}
	return nil
}

func distanceMeters(from, to coordinate) float64 {
	latitude1 := from.latitude * math.Pi / 180
	latitude2 := to.latitude * math.Pi / 180
	deltaLatitude := latitude2 - latitude1
	deltaLongitude := (to.longitude - from.longitude) * math.Pi / 180
	a := math.Sin(deltaLatitude/2)*math.Sin(deltaLatitude/2) +
		math.Cos(latitude1)*math.Cos(latitude2)*math.Sin(deltaLongitude/2)*math.Sin(deltaLongitude/2)
	a = math.Max(0, math.Min(1, a))
	return earthRadiusMeters * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
