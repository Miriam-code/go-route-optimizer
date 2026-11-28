package instance

import (
	"bufio"
	"fmt"
	"io"
	"math/rand"
)

// WriteGridOSM écrit une carte OSM en quadrillage (rues espacées d'environ
// 100 m, autour de Paris). Les nœuds sont numérotés de 1 à rows*cols.
// oneWayRatio est la proportion de rues à sens unique.
func WriteGridOSM(w io.Writer, rows, cols int, oneWayRatio float64, seed int64) error {
	random := rand.New(rand.NewSource(seed))
	const step = 0.0009 // environ 100 m
	id := func(row, col int) int { return row*cols + col + 1 }

	out := bufio.NewWriter(w)
	fmt.Fprintln(out, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintln(out, `<osm version="0.6">`)
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			fmt.Fprintf(out, "  <node id=\"%d\" lat=\"%.6f\" lon=\"%.6f\"/>\n", id(row, col), 48.85+float64(row)*step, 2.35+float64(col)*step*1.5)
		}
	}

	wayID := 1000000
	writeWay := func(refs []int) {
		wayID++
		fmt.Fprintf(out, "  <way id=\"%d\">\n", wayID)
		for _, ref := range refs {
			fmt.Fprintf(out, "    <nd ref=\"%d\"/>\n", ref)
		}
		fmt.Fprintln(out, `    <tag k="highway" v="residential"/>`)
		if random.Float64() < oneWayRatio {
			fmt.Fprintln(out, `    <tag k="oneway" v="yes"/>`)
		}
		fmt.Fprintln(out, "  </way>")
	}
	for row := 0; row < rows; row++ { // rues horizontales
		var refs []int
		for col := 0; col < cols; col++ {
			refs = append(refs, id(row, col))
		}
		writeWay(refs)
	}
	for col := 0; col < cols; col++ { // rues verticales
		var refs []int
		for row := 0; row < rows; row++ {
			refs = append(refs, id(row, col))
		}
		writeWay(refs)
	}
	fmt.Fprintln(out, "</osm>")
	return out.Flush()
}
