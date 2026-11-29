package osm

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// BBox est une zone rectangulaire en degrés (WGS84).
type BBox struct {
	South, West, North, East float64
}

func (b BBox) contains(c coordinate) bool {
	return c.latitude >= b.South && c.latitude <= b.North && c.longitude >= b.West && c.longitude <= b.East
}

func (b BBox) valid() bool {
	return b.South < b.North && b.West < b.East &&
		b.South >= -90 && b.North <= 90 && b.West >= -180 && b.East <= 180
}

// ExtractStats résume ce qui a été conservé par Extract.
type ExtractStats struct {
	NodesRead, WaysRead int // éléments lus dans la source
	Nodes, Ways         int // éléments écrits
}

// Extract lit un document OSM XML (par exemple un extrait complet d'une
// ville) et écrit un document OSM XML réduit, lisible par Load, qui ne
// contient que les routes carrossables (même filtre que Load) situées dans
// la zone. Les routes qui sortent de la zone sont coupées en tronçons
// continus de nœuds intérieurs, ce qui garantit que chaque référence de
// nœud existe dans le fichier produit. La lecture est en flux : seuls les
// nœuds de la zone sont gardés en mémoire.
func Extract(reader io.Reader, writer io.Writer, box BBox) (ExtractStats, error) {
	if !box.valid() {
		return ExtractStats{}, fmt.Errorf("invalid bounding box %+v", box)
	}
	decoder := xml.NewDecoder(reader)
	inside := make(map[int64]coordinate)
	var runs []roadWay
	stats := ExtractStats{}

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return stats, fmt.Errorf("decode OSM XML: %w", err)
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
				return stats, fmt.Errorf("decode OSM node: %w", err)
			}
			stats.NodesRead++
			c := coordinate{latitude: element.Latitude, longitude: element.Longitude}
			if box.contains(c) {
				inside[element.ID] = c
			}
		case "way":
			var element wayElement
			if err := decoder.DecodeElement(&element, &start); err != nil {
				return stats, fmt.Errorf("decode OSM way: %w", err)
			}
			stats.WaysRead++
			tags := make(map[string]string, len(element.Tags))
			for _, tag := range element.Tags {
				tags[tag.Key] = tag.Value
			}
			if !isVehicleRoad(tags) {
				continue
			}
			// Découpe en tronçons de nœuds consécutifs situés dans la zone.
			var current []int64
			flush := func() {
				if len(current) >= 2 {
					runs = append(runs, roadWay{id: element.ID, refs: current, tags: tags})
				}
				current = nil
			}
			for _, node := range element.Nodes {
				if _, ok := inside[node.Reference]; ok {
					current = append(current, node.Reference)
				} else {
					flush()
				}
			}
			flush()
		default:
			if err := decoder.Skip(); err != nil {
				return stats, fmt.Errorf("skip OSM element %q: %w", start.Name.Local, err)
			}
		}
	}
	if len(runs) == 0 {
		return stats, ErrNoRoutableRoads
	}

	used := make(map[int64]bool)
	for _, run := range runs {
		for _, ref := range run.refs {
			used[ref] = true
		}
	}
	ids := make([]int64, 0, len(used))
	for id := range used {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	out := bufio.NewWriter(writer)
	fmt.Fprintln(out, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintln(out, `<osm version="0.6" generator="go-route-optimizer osm-extract">`)
	fmt.Fprintf(out, "  <bounds minlat=\"%.7f\" minlon=\"%.7f\" maxlat=\"%.7f\" maxlon=\"%.7f\"/>\n", box.South, box.West, box.North, box.East)
	for _, id := range ids {
		c := inside[id]
		fmt.Fprintf(out, "  <node id=\"%d\" lat=\"%.7f\" lon=\"%.7f\"/>\n", id, c.latitude, c.longitude)
	}
	// Une route coupée donne plusieurs tronçons : chacun reçoit un nouvel
	// identifiant, l'identifiant d'origine est conservé dans un tag.
	for index, run := range runs {
		fmt.Fprintf(out, "  <way id=\"%d\">\n", index+1)
		for _, ref := range run.refs {
			fmt.Fprintf(out, "    <nd ref=\"%d\"/>\n", ref)
		}
		keys := make([]string, 0, len(run.tags))
		for key := range run.tags {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Fprintf(out, "    <tag k=\"%s\" v=\"%s\"/>\n", escape(key), escape(run.tags[key]))
		}
		fmt.Fprintf(out, "    <tag k=\"source:way_id\" v=\"%d\"/>\n", run.id)
		fmt.Fprintln(out, "  </way>")
	}
	fmt.Fprintln(out, "</osm>")
	stats.Nodes, stats.Ways = len(ids), len(runs)
	return stats, out.Flush()
}

// escape protège les caractères spéciaux XML d'une valeur d'attribut.
func escape(value string) string {
	var builder strings.Builder
	_ = xml.EscapeText(&builder, []byte(value))
	return builder.String()
}
