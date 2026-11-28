// Package instance génère et sérialise des jeux de test reproductibles pour
// le TSP et le VRP : un dépôt, des points de livraison et leurs demandes.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"sort"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
	"go-route-optimizer/internal/vrp"
)

var ErrNotEnoughNodes = errors.New("not enough reachable road nodes for the requested customers")

// Customer est un point de livraison.
type Customer struct {
	Node   graph.NodeID `json:"node"`
	Demand int          `json:"demand"`
}

// Instance est un jeu de test complet, sérialisable en JSON.
type Instance struct {
	Name      string       `json:"name,omitempty"`
	Map       string       `json:"map,omitempty"`
	Seed      int64        `json:"seed"`
	Depot     graph.NodeID `json:"depot"`
	Customers []Customer   `json:"customers"`
	Vehicles  int          `json:"vehicles"`
	Capacity  int          `json:"capacity"`
}

// Options paramètre la génération. Les valeurs nulles prennent un défaut.
type Options struct {
	Name      string
	Map       string
	Seed      int64
	Customers int          // nombre de points de livraison (défaut 10)
	Depot     graph.NodeID // 0 : nœud le plus proche du barycentre
	MinDemand int          // défaut 1
	MaxDemand int          // défaut 10
	Vehicles  int          // défaut 3
	// Capacity : 0 calcule une capacité qui laisse ~25 % de marge
	// sur la flotte : ceil(1.25 * demande totale / véhicules).
	Capacity int
}

// Generate tire au hasard (avec une graine fixe) des points de livraison parmi
// les nœuds du graphe atteignables depuis le dépôt ET capables d'y revenir,
// afin que toute instance générée admette au moins une solution.
func Generate(network *graph.Graph, options Options) (Instance, error) {
	if network == nil {
		return Instance{}, errors.New("graph is nil")
	}
	options = withDefaults(options)
	if options.MinDemand < 0 || options.MaxDemand < options.MinDemand {
		return Instance{}, fmt.Errorf("invalid demand range [%d, %d]", options.MinDemand, options.MaxDemand)
	}

	depot := options.Depot
	if depot == 0 {
		var err error
		if depot, err = centralNode(network); err != nil {
			return Instance{}, err
		}
	} else if !network.HasNode(depot) {
		return Instance{}, fmt.Errorf("depot %d: %w", depot, graph.ErrNodeNotFound)
	}

	candidates, err := roundTripNodes(network, depot)
	if err != nil {
		return Instance{}, err
	}
	if len(candidates) < options.Customers {
		return Instance{}, fmt.Errorf("%w: %d requested, %d available around depot %d",
			ErrNotEnoughNodes, options.Customers, len(candidates), depot)
	}

	random := rand.New(rand.NewSource(options.Seed))
	random.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	selected := candidates[:options.Customers]
	sort.Slice(selected, func(i, j int) bool { return selected[i] < selected[j] })

	result := Instance{
		Name:      options.Name,
		Map:       options.Map,
		Seed:      options.Seed,
		Depot:     depot,
		Customers: make([]Customer, len(selected)),
		Vehicles:  options.Vehicles,
		Capacity:  options.Capacity,
	}
	total, largest := 0, 0
	for index, node := range selected {
		demand := options.MinDemand + random.Intn(options.MaxDemand-options.MinDemand+1)
		result.Customers[index] = Customer{Node: node, Demand: demand}
		total += demand
		largest = max(largest, demand)
	}
	if result.Capacity == 0 {
		result.Capacity = max(largest, int(math.Ceil(1.25*float64(total)/float64(result.Vehicles))), 1)
	}
	return result, nil
}

func withDefaults(options Options) Options {
	if options.Customers <= 0 {
		options.Customers = 10
	}
	if options.MinDemand == 0 && options.MaxDemand == 0 {
		options.MinDemand, options.MaxDemand = 1, 10
	}
	if options.Vehicles <= 0 {
		options.Vehicles = 3
	}
	return options
}

// centralNode renvoie le nœud le plus proche du barycentre des coordonnées,
// ce qui imite un dépôt placé au centre de la zone desservie.
func centralNode(network *graph.Graph) (graph.NodeID, error) {
	ids := sortedIDs(network)
	if len(ids) == 0 {
		return 0, errors.New("graph has no nodes")
	}
	var latitude, longitude float64
	for _, id := range ids {
		node, _ := network.Node(id)
		latitude += node.Latitude
		longitude += node.Longitude
	}
	center := graph.Node{Latitude: latitude / float64(len(ids)), Longitude: longitude / float64(len(ids))}

	best, bestDistance := ids[0], math.Inf(1)
	for _, id := range ids {
		node, _ := network.Node(id)
		// Un dépôt isolé (sans voisin) donnerait une instance vide.
		if edges, _ := network.Neighbors(id); len(edges) == 0 {
			continue
		}
		if value := shortestpath.HaversineMeters(node, center); value < bestDistance {
			best, bestDistance = id, value
		}
	}
	return best, nil
}

// roundTripNodes renvoie les nœuds v != depot tels que depot -> v et v -> depot
// existent, triés par identifiant pour un tirage reproductible.
func roundTripNodes(network *graph.Graph, depot graph.NodeID) ([]graph.NodeID, error) {
	forward, err := shortestpath.Dijkstra(network, depot)
	if err != nil {
		return nil, err
	}
	backward, err := shortestpath.Dijkstra(reverse(network), depot)
	if err != nil {
		return nil, err
	}
	nodes := make([]graph.NodeID, 0)
	for _, id := range sortedIDs(network) {
		if id == depot {
			continue
		}
		_, out := forward.Distances[id]
		_, back := backward.Distances[id]
		if out && back {
			nodes = append(nodes, id)
		}
	}
	return nodes, nil
}

func reverse(network *graph.Graph) *graph.Graph {
	reversed := graph.New()
	ids := sortedIDs(network)
	for _, id := range ids {
		node, _ := network.Node(id)
		_ = reversed.AddNode(node)
	}
	for _, id := range ids {
		edges, _ := network.Neighbors(id)
		for _, edge := range edges {
			_ = reversed.AddEdge(edge.To, id, edge.Weight)
		}
	}
	return reversed
}

func sortedIDs(network *graph.Graph) []graph.NodeID {
	ids := network.NodeIDs()
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// NodeIDs renvoie le dépôt suivi des clients, prêt pour distance.Compute.
func (instance Instance) NodeIDs() []graph.NodeID {
	ids := []graph.NodeID{instance.Depot}
	for _, customer := range instance.Customers {
		ids = append(ids, customer.Node)
	}
	return ids
}

// Problem convertit l'instance pour vrp.ClarkeWright.
func (instance Instance) Problem() vrp.Problem {
	customers := make([]vrp.Customer, len(instance.Customers))
	for index, customer := range instance.Customers {
		customers[index] = vrp.Customer{Node: customer.Node, Demand: customer.Demand}
	}
	return vrp.Problem{Depot: instance.Depot, Customers: customers, Vehicles: instance.Vehicles, Capacity: instance.Capacity}
}

// Write écrit l'instance en JSON indenté.
func (instance Instance) Write(writer io.Writer) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(instance)
}

// Read lit une instance JSON.
func Read(reader io.Reader) (Instance, error) {
	var result Instance
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return Instance{}, fmt.Errorf("decode instance: %w", err)
	}
	return result, nil
}

// ReadFile lit une instance JSON depuis un fichier.
func ReadFile(path string) (Instance, error) {
	file, err := os.Open(path)
	if err != nil {
		return Instance{}, err
	}
	defer file.Close()
	return Read(file)
}
