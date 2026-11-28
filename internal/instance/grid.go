package instance

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/rand"
)

// GridOptions décrit un réseau routier synthétique en damier.
type GridOptions struct {
	Rows, Cols    int
	OriginLat     float64 // coin sud-ouest (défaut : Paris)
	OriginLon     float64
	SpacingMeters float64 // défaut 100 m
	OneWayRatio   float64 // proportion de rues à sens unique, entre 0 et 1
	Jitter        float64 // déplacement aléatoire des nœuds, fraction de l'espacement
	Seed          int64
}

// WriteGridOSM écrit un fichier OSM XML en damier, lisible par internal/osm.
// Les nœuds sont numérotés à partir de 1, ligne par ligne ; les rues
// horizontales et verticales sont des « highway=residential ».
func WriteGridOSM(writer io.Writer, options GridOptions) error {
	if options.Rows < 2 || options.Cols < 2 {
		return fmt.Errorf("grid must be at least 2x2, got %dx%d", options.Rows, options.Cols)
	}
	if options.OriginLat == 0 && options.OriginLon == 0 {
		options.OriginLat, options.OriginLon = 48.85, 2.35
	}
	if options.SpacingMeters <= 0 {
		options.SpacingMeters = 100
	}
	random := rand.New(rand.NewSource(options.Seed))
	latStep := options.SpacingMeters / 111_195.0
	lonStep := latStep / math.Cos(options.OriginLat*math.Pi/180)
	id := func(row, col int) int { return row*options.Cols + col + 1 }

	out := bufio.NewWriter(writer)
	fmt.Fprintln(out, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintln(out, `<osm version="0.6" generator="go-route-optimizer grid">`)
	for row := 0; row < options.Rows; row++ {
		for col := 0; col < options.Cols; col++ {
			lat := options.OriginLat + (float64(row)+options.Jitter*(random.Float64()-0.5))*latStep
			lon := options.OriginLon + (float64(col)+options.Jitter*(random.Float64()-0.5))*lonStep
			fmt.Fprintf(out, "  <node id=\"%d\" lat=\"%.7f\" lon=\"%.7f\"/>\n", id(row, col), lat, lon)
		}
	}

	wayID := 1_000_000
	writeWay := func(refs []int) {
		wayID++
		fmt.Fprintf(out, "  <way id=\"%d\">\n   ", wayID)
		for _, ref := range refs {
			fmt.Fprintf(out, " <nd ref=\"%d\"/>", ref)
		}
		fmt.Fprintln(out)
		fmt.Fprintln(out, `    <tag k="highway" v="residential"/>`)
		if random.Float64() < options.OneWayRatio {
			fmt.Fprintln(out, `    <tag k="oneway" v="yes"/>`)
		}
		fmt.Fprintln(out, "  </way>")
	}
	for row := 0; row < options.Rows; row++ {
		refs := make([]int, options.Cols)
		for col := range refs {
			refs[col] = id(row, col)
		}
		writeWay(refs)
	}
	for col := 0; col < options.Cols; col++ {
		refs := make([]int, options.Rows)
		for row := range refs {
			refs[row] = id(row, col)
		}
		writeWay(refs)
	}
	fmt.Fprintln(out, "</osm>")
	return out.Flush()
}
