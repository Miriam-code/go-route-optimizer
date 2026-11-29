package evaluation

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/tsp"
)

// Types de référence pour le calcul de l'écart.
const (
	ReferenceExact        = "exact"         // optimum prouvé (Held-Karp)
	ReferenceBestObserved = "best-observed" // meilleure tournée trouvée, pas forcément optimale
)

// TSPRow est le résultat d'une méthode sur une instance TSP.
type TSPRow struct {
	Map           string
	Clients       int
	Method        string
	Distance      float64 // mètres
	Reference     float64 // mètres
	ReferenceKind string
	GapPercent    float64 // (distance - référence) / référence × 100
	Time          time.Duration
	Valid         bool
}

func (TSPRow) header() []string {
	return []string{"map", "clients", "method", "distance_m", "reference_m", "reference_kind", "gap_percent", "median_time_us", "valid"}
}

func (r TSPRow) record() []string {
	return []string{r.Map, itoa(r.Clients), r.Method, ftoa(r.Distance), ftoa(r.Reference), r.ReferenceKind,
		ftoa(r.GapPercent), ftoa(micros(r.Time)), strconv.FormatBool(r.Valid)}
}

type tspMethod struct {
	name string
	run  func(*distance.Matrix, graph.NodeID) (tsp.Tour, error)
}

// tspMethods renvoie les méthodes comparées. Les temps des méthodes
// d'amélioration incluent la construction par plus proche voisin, pour
// refléter le coût réel du pipeline complet.
func tspMethods() []tspMethod {
	improve := func(steps ...func(*distance.Matrix, tsp.Tour) (tsp.Tour, error)) func(*distance.Matrix, graph.NodeID) (tsp.Tour, error) {
		return func(matrix *distance.Matrix, depot graph.NodeID) (tsp.Tour, error) {
			tour, err := tsp.NearestNeighbor(matrix, depot)
			for _, step := range steps {
				if err != nil {
					return tsp.Tour{}, err
				}
				tour, err = step(matrix, tour)
			}
			return tour, err
		}
	}
	return []tspMethod{
		{"nearest-neighbor", tsp.NearestNeighbor},
		{"nn+2-opt", improve(tsp.TwoOpt)},
		{"nn+or-opt", improve(tsp.OrOpt)},
		{"nn+2-opt+or-opt", improve(tsp.TwoOpt, tsp.OrOpt)},
	}
}

// CompareTSP lance chaque heuristique sur la même matrice. Si l'instance a au
// plus exactLimit clients, l'optimum est calculé par Held-Karp et sert de
// référence ; sinon la référence est la meilleure tournée observée.
func CompareTSP(matrix *distance.Matrix, depot graph.NodeID, mapName string, repeats, exactLimit int) ([]TSPRow, error) {
	clients := len(matrix.NodeIDs()) - 1
	methods := tspMethods()
	if clients <= min(exactLimit, MaxExactClients) {
		methods = append(methods, tspMethod{"exact-held-karp", ExactTSP})
	}

	var rows []TSPRow
	for _, method := range methods {
		var tour tsp.Tour
		elapsed, err := Measure(repeats, func() error {
			var err error
			tour, err = method.run(matrix, depot)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("%s with %d clients: %w", method.name, clients, err)
		}
		rows = append(rows, TSPRow{
			Map: mapName, Clients: clients, Method: method.name, Distance: tour.Distance,
			Time: elapsed, Valid: CheckTour(matrix, depot, tour) == nil,
		})
	}

	reference, kind := math.Inf(1), ReferenceBestObserved
	for _, row := range rows {
		if !row.Valid {
			continue
		}
		if row.Method == "exact-held-karp" {
			reference, kind = row.Distance, ReferenceExact
			break
		}
		reference = math.Min(reference, row.Distance)
	}
	if math.IsInf(reference, 1) {
		return rows, errors.New("no valid tour to use as reference")
	}
	for index := range rows {
		rows[index].Reference, rows[index].ReferenceKind = reference, kind
		if reference > 0 {
			rows[index].GapPercent = (rows[index].Distance - reference) / reference * 100
		}
	}
	return rows, nil
}
