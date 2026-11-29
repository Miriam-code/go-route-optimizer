package distance

import (
	"errors"
	"fmt"
	"math"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
)

// Snap rattache des coordonnées GPS au nœud du graphe le plus proche à vol
// d'oiseau (distance haversine). Méthode retenue (spec §4.5) : parcours
// linéaire de tous les nœuds, en O(V) par point. C'est suffisant pour
// quelques dizaines de points sur une ville ; un index spatial (grille,
// k-d tree) serait nécessaire pour des milliers de points.
//
// Tous les nœuds du graphe appartiennent à une route carrossable (l'import
// ne garde que ceux-là), donc le point est toujours rattaché à une route.
// En cas d'égalité, le plus petit identifiant gagne, pour un résultat
// déterministe. La distance de rattachement est renvoyée en mètres pour que
// l'appelant puisse signaler un point très éloigné du réseau.
func Snap(network *graph.Graph, latitude, longitude float64) (graph.NodeID, float64, error) {
	if network == nil {
		return 0, 0, errors.New("graph is nil")
	}
	if math.IsNaN(latitude) || math.IsNaN(longitude) || latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return 0, 0, fmt.Errorf("invalid coordinates %v,%v", latitude, longitude)
	}
	point := graph.Node{Latitude: latitude, Longitude: longitude}
	best, bestDistance, found := graph.NodeID(0), math.Inf(1), false
	for _, id := range network.NodeIDs() {
		node, _ := network.Node(id)
		d := shortestpath.HaversineMeters(point, node)
		if !found || d < bestDistance || (d == bestDistance && id < best) {
			best, bestDistance, found = id, d, true
		}
	}
	if !found {
		return 0, 0, errors.New("graph has no nodes")
	}
	return best, bestDistance, nil
}
