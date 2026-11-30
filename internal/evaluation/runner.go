package evaluation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/instance"
	"go-route-optimizer/internal/osm"
)

// Config décrit une campagne d'expériences complète.
type Config struct {
	Maps         []string // fichiers OSM XML, du plus petit au plus grand
	Pairs        int      // paires origine-destination par carte (Dijkstra vs A*)
	ClientCounts []int    // tailles d'instance TSP et VRP
	Vehicles     []int    // configurations de flotte testées pour le VRP
	MinDemand    int
	MaxDemand    int
	Repeats      int   // répétitions par mesure de temps (médiane)
	ExactLimit   int   // nombre maximal de clients pour l'optimum exact
	Seed         int64 // graine des tirages (paires, clients, demandes)
}

func (c Config) validate() error {
	switch {
	case len(c.Maps) == 0:
		return errors.New("at least one map is required")
	case c.Pairs < 0 || c.Repeats < 1:
		return errors.New("pairs must be >= 0 and repeats >= 1")
	case c.MinDemand < 0 || c.MaxDemand < c.MinDemand:
		return errors.New("invalid demand range")
	}
	for _, n := range c.ClientCounts {
		if n < 1 {
			return errors.New("client counts must be positive")
		}
	}
	for _, v := range c.Vehicles {
		if v < 1 {
			return errors.New("vehicle counts must be positive")
		}
	}
	return nil
}

// MapRow décrit une carte et le temps de son import.
type MapRow struct {
	Map    string
	Nodes  int
	Edges  int
	Import time.Duration
}

func (MapRow) header() []string { return []string{"map", "nodes", "edges", "import_time_us"} }
func (r MapRow) record() []string {
	return []string{r.Map, itoa(r.Nodes), itoa(r.Edges), ftoa(micros(r.Import))}
}

// InstanceRow décrit une instance générée et le coût de sa matrice.
type InstanceRow struct {
	Map              string
	Clients          int
	Depot            int64
	Seed             int64
	MatrixTime       time.Duration
	UnreachablePairs int
}

func (InstanceRow) header() []string {
	return []string{"map", "clients", "depot", "seed", "matrix_time_us", "unreachable_pairs"}
}
func (r InstanceRow) record() []string {
	return []string{r.Map, itoa(r.Clients), fmt.Sprint(r.Depot), fmt.Sprint(r.Seed), ftoa(micros(r.MatrixTime)), itoa(r.UnreachablePairs)}
}

// Report regroupe tous les résultats d'une campagne.
type Report struct {
	Config        Config
	Started       time.Time
	Maps          []MapRow
	Instances     []InstanceRow
	ShortestPaths []ShortestPathRow
	TSP           []TSPRow
	VRP           []VRPRow
	Skipped       []string // expériences impossibles (carte trop petite, etc.)
}

// Run exécute la campagne. Les étapes (import, routage, matrice,
// optimisation) sont mesurées séparément. log reçoit l'avancement.
func Run(config Config, log io.Writer) (*Report, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = io.Discard
	}
	report := &Report{Config: config, Started: time.Now()}

	for _, mapPath := range config.Maps {
		name := filepath.Base(mapPath)
		fmt.Fprintf(log, "== %s\n", name)

		start := time.Now()
		network, err := osm.LoadFile(mapPath)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", mapPath, err)
		}
		mapRow := MapRow{Map: name, Nodes: len(network.NodeIDs()), Edges: CountEdges(network), Import: time.Since(start)}
		report.Maps = append(report.Maps, mapRow)
		fmt.Fprintf(log, "   %d nodes, %d edges, import %v\n", mapRow.Nodes, mapRow.Edges, mapRow.Import.Round(time.Millisecond))

		if config.Pairs > 0 {
			pairs, err := RandomPairs(network, config.Pairs, config.Seed)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			rows, err := CompareShortestPaths(network, name, pairs, config.Repeats)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			report.ShortestPaths = append(report.ShortestPaths, rows...)
			fmt.Fprintf(log, "   shortest paths: %d pairs\n", len(pairs))
		}

		for _, clients := range config.ClientCounts {
			generated, err := instance.Generate(network, instance.Options{
				Map: name, Seed: config.Seed, Customers: clients,
				MinDemand: config.MinDemand, MaxDemand: config.MaxDemand, Vehicles: 1,
			})
			if err != nil {
				report.Skipped = append(report.Skipped, fmt.Sprintf("%s, %d clients: %v", name, clients, err))
				fmt.Fprintf(log, "   skip %d clients: %v\n", clients, err)
				continue
			}

			var matrix *distance.Matrix
			start := time.Now()
			if matrix, err = distance.Compute(network, generated.NodeIDs()); err != nil {
				return nil, fmt.Errorf("%s matrix: %w", name, err)
			}
			report.Instances = append(report.Instances, InstanceRow{
				Map: name, Clients: clients, Depot: int64(generated.Depot), Seed: config.Seed,
				MatrixTime: time.Since(start), UnreachablePairs: unreachablePairs(matrix),
			})

			tspRows, err := CompareTSP(matrix, generated.Depot, name, config.Repeats, config.ExactLimit)
			if err != nil {
				report.Skipped = append(report.Skipped, fmt.Sprintf("%s, TSP %d clients: %v", name, clients, err))
				fmt.Fprintf(log, "   skip TSP %d clients: %v\n", clients, err)
			} else {
				report.TSP = append(report.TSP, tspRows...)
			}

			for _, vehicles := range config.Vehicles {
				problem := generated.Problem()
				problem.Vehicles = vehicles
				problem.Capacity = autoCapacity(generated, vehicles)
				vrpRows, err := CompareVRP(matrix, problem, name, config.Repeats)
				if err != nil {
					report.Skipped = append(report.Skipped, fmt.Sprintf("%s, VRP %d clients %d vehicles: %v", name, clients, vehicles, err))
					continue
				}
				report.VRP = append(report.VRP, vrpRows...)
			}
			fmt.Fprintf(log, "   %d clients done\n", clients)
		}
	}
	return report, nil
}

// autoCapacity reprend la règle de internal/instance : demande totale
// répartie sur la flotte, avec 25 % de marge, et au moins la plus grosse demande.
func autoCapacity(in instance.Instance, vehicles int) int {
	total, largest := 0, 0
	for _, c := range in.Customers {
		total += c.Demand
		largest = max(largest, c.Demand)
	}
	return max(largest, (125*total+100*vehicles-1)/(100*vehicles))
}

func unreachablePairs(matrix *distance.Matrix) int {
	count := 0
	for _, from := range matrix.NodeIDs() {
		for _, to := range matrix.NodeIDs() {
			if _, ok := matrix.Distance(from, to); !ok {
				count++
			}
		}
	}
	return count
}

// WriteDir écrit un CSV par type de résultat et un fichier de métadonnées
// (paramètres, machine, version de Go) pour la reproductibilité.
func (r *Report) WriteDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name  string
		write func(io.Writer) error
	}{
		{"maps.csv", func(w io.Writer) error { return WriteCSV(w, r.Maps) }},
		{"instances.csv", func(w io.Writer) error { return WriteCSV(w, r.Instances) }},
		{"shortest_paths.csv", func(w io.Writer) error { return WriteCSV(w, r.ShortestPaths) }},
		{"tsp.csv", func(w io.Writer) error { return WriteCSV(w, r.TSP) }},
		{"vrp.csv", func(w io.Writer) error { return WriteCSV(w, r.VRP) }},
		{"metadata.txt", r.writeMetadata},
	}
	for _, f := range files {
		if err := writeFile(filepath.Join(dir, f.name), f.write); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path string, write func(io.Writer) error) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(file); err != nil {
		file.Close()
		return fmt.Errorf("%s: %w", path, err)
	}
	return file.Close()
}

func (r *Report) writeMetadata(w io.Writer) error {
	c := r.Config
	ints := func(values []int) string { return strings.Trim(fmt.Sprint(values), "[]") }
	_, err := fmt.Fprintf(w, `date: %s
go: %s
os/arch: %s/%s
cpus: %d
maps: %s
pairs_per_map: %d
client_counts: %s
vehicles: %s
demand_range: %d-%d
capacity: ceil(1.25 * total_demand / vehicles), at least the largest demand
repeats: %d (median time)
exact_limit: %d clients (Held-Karp)
seed: %d
reference: "exact" = Held-Karp optimum; "best-observed" = best heuristic tour (not necessarily optimal)
units: distances in meters, times in microseconds
skipped: %d
%s`,
		r.Started.Format(time.RFC3339), runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(),
		strings.Join(c.Maps, ", "), c.Pairs, ints(c.ClientCounts), ints(c.Vehicles), c.MinDemand, c.MaxDemand,
		c.Repeats, c.ExactLimit, c.Seed, len(r.Skipped), bullet(r.Skipped))
	return err
}

func bullet(lines []string) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString("  - " + line + "\n")
	}
	return b.String()
}
