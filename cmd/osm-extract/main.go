// osm-extract découpe un gros extrait OSM XML (éventuellement compressé en
// .gz) en un petit fichier ne contenant que les routes d'une zone.
//
//	go run ./cmd/osm-extract -in data/Paris.osm.gz -bbox 48.790,2.296,48.870,2.416 -out data/paris-large.osm
//
// La zone est donnée dans l'ordre sud,ouest,nord,est (comme Overpass).
package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"go-route-optimizer/internal/osm"
)

func main() {
	in := flag.String("in", "", "source OSM XML file (.osm or .osm.gz)")
	bbox := flag.String("bbox", "", "south,west,north,east in degrees")
	out := flag.String("out", "", "output OSM XML file")
	flag.Parse()
	if *in == "" || *bbox == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*in, *bbox, *out); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(inPath, bboxValue, outPath string) error {
	box, err := parseBBox(bboxValue)
	if err != nil {
		return err
	}
	source, err := os.Open(inPath)
	if err != nil {
		return err
	}
	defer source.Close()

	var reader io.Reader = source
	if strings.HasSuffix(inPath, ".gz") {
		gz, err := gzip.NewReader(source)
		if err != nil {
			return err
		}
		defer gz.Close()
		reader = gz
	}

	target, err := os.Create(outPath)
	if err != nil {
		return err
	}
	start := time.Now()
	stats, err := osm.Extract(reader, target, box)
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(outPath)
		return err
	}
	fmt.Printf("%s: read %d nodes / %d ways, kept %d nodes / %d road segments in %v\n",
		outPath, stats.NodesRead, stats.WaysRead, stats.Nodes, stats.Ways, time.Since(start).Round(time.Second))
	return nil
}

func parseBBox(value string) (osm.BBox, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 4 {
		return osm.BBox{}, fmt.Errorf("bbox must be south,west,north,east")
	}
	var numbers [4]float64
	for i, part := range parts {
		n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil {
			return osm.BBox{}, fmt.Errorf("bbox: %w", err)
		}
		numbers[i] = n
	}
	return osm.BBox{South: numbers[0], West: numbers[1], North: numbers[2], East: numbers[3]}, nil
}
