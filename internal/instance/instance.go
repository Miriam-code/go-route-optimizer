// Package instance génère des jeux de test : un dépôt, des clients et leurs demandes.
package instance

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/rand"
	"os"
	"sort"

	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/shortestpath"
	"go-route-optimizer/internal/vrp"
)

type Customer struct {
	Node   graph.NodeID `json:"node"`
	Demand int          `json:"demand"`
}

type Instance struct {
	Map       string       `json:"map"`
	Seed      int64        `json:"seed"`
	Depot     graph.NodeID `json:"depot"`
	Customers []Customer   `json:"customers"`
	Vehicles  int          `json:"vehicles"`
	Capacity  int          `json:"capacity"`
}

type Options struct {
	Map       string
	Seed      int64
	Depot     graph.NodeID // 0 = nœud le plus proche du centre
	Customers int
	MinDemand int
	MaxDemand int
	Vehicles  int
	Capacity  int // 0 = calculée automatiquement
}

// Generate tire des clients au hasard parmi les nœuds où l'on peut aller
// depuis le dépôt et d'où l'on peut revenir. Même graine = même instance.
func Generate(network *graph.Graph, options Options) (Instance, error) {
	reversed := reverse(network)
	depot := options.Depot
	var candidates []graph.NodeID
	if depot == 0 {
		depot, candidates = centralDepot(network, reversed)
	} else {
		if !network.HasNode(depot) {
			return Instance{}, errors.New("depot not in graph")
		}
		candidates = roundTripNodes(network, reversed, depot)
	}
	if len(candidates) < options.Customers {
		return Instance{}, errors.New("not enough reachable nodes for the requested customers")
	}

	random := rand.New(rand.NewSource(options.Seed))
	random.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	chosen := candidates[:options.Customers]
	sort.Slice(chosen, func(i, j int) bool { return chosen[i] < chosen[j] })

	result := Instance{Map: options.Map, Seed: options.Seed, Depot: depot, Vehicles: options.Vehicles, Capacity: options.Capacity}
	total, largest := 0, 0
	for _, node := range chosen {
		demand := options.MinDemand + random.Intn(options.MaxDemand-options.MinDemand+1)
		result.Customers = append(result.Customers, Customer{node, demand})
		total += demand
		largest = max(largest, demand)
	}
	// Capacité automatique : demande totale répartie sur la flotte + 25 % de marge.
	if result.Capacity == 0 {
		result.Capacity = max(largest, int(math.Ceil(1.25*float64(total)/float64(result.Vehicles))))
	}
	return result, nil
}

// centralDepot choisit comme dépôt le nœud le plus proche du centre de la
// carte qui est relié, dans les deux sens, à au moins la moitié des nœuds.
// Sans cette condition, le dépôt peut tomber dans un petit morceau de réseau
// isolé (voie privée, rue coupée par le bord de la carte).
func centralDepot(network, reversed *graph.Graph) (graph.NodeID, []graph.NodeID) {
	ids := sortedIDs(network)
	var lat, lon float64
	for _, id := range ids {
		node, _ := network.Node(id)
		lat += node.Latitude
		lon += node.Longitude
	}
	center := graph.Node{Latitude: lat / float64(len(ids)), Longitude: lon / float64(len(ids))}

	byDistance := make(map[graph.NodeID]float64, len(ids))
	for _, id := range ids {
		node, _ := network.Node(id)
		byDistance[id] = shortestpath.HaversineMeters(node, center)
	}
	sort.SliceStable(ids, func(i, j int) bool { return byDistance[ids[i]] < byDistance[ids[j]] })

	seen := make(map[graph.NodeID]bool)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		candidates := roundTripNodes(network, reversed, id)
		if 2*(len(candidates)+1) >= len(ids) {
			return id, candidates
		}
		// Les nœuds de ce morceau isolé donneraient le même résultat.
		seen[id] = true
		for _, other := range candidates {
			seen[other] = true
		}
	}
	return ids[0], roundTripNodes(network, reversed, ids[0])
}

// reverse renvoie le graphe avec tous les arcs inversés.
func reverse(network *graph.Graph) *graph.Graph {
	reversed := graph.New()
	for _, id := range sortedIDs(network) {
		node, _ := network.Node(id)
		reversed.AddNode(node)
	}
	for _, id := range sortedIDs(network) {
		edges, _ := network.Neighbors(id)
		for _, edge := range edges {
			reversed.AddEdge(edge.To, id, edge.Weight)
		}
	}
	return reversed
}

// roundTripNodes renvoie les nœuds accessibles depuis le dépôt et qui peuvent
// y revenir. Pour le retour, on lance Dijkstra sur le graphe inversé.
func roundTripNodes(network, reversed *graph.Graph, depot graph.NodeID) []graph.NodeID {
	forward, _ := shortestpath.Dijkstra(network, depot)
	backward, _ := shortestpath.Dijkstra(reversed, depot)
	var nodes []graph.NodeID
	for _, id := range sortedIDs(network) {
		_, out := forward.Distances[id]
		_, back := backward.Distances[id]
		if id != depot && out && back {
			nodes = append(nodes, id)
		}
	}
	return nodes
}

// sortedIDs trie les nœuds pour que le tirage soit reproductible.
func sortedIDs(network *graph.Graph) []graph.NodeID {
	ids := network.NodeIDs()
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// NodeIDs renvoie le dépôt puis les clients (pour distance.Compute).
func (in Instance) NodeIDs() []graph.NodeID {
	ids := []graph.NodeID{in.Depot}
	for _, c := range in.Customers {
		ids = append(ids, c.Node)
	}
	return ids
}

// Problem convertit l'instance pour vrp.ClarkeWright.
func (in Instance) Problem() vrp.Problem {
	var customers []vrp.Customer
	for _, c := range in.Customers {
		customers = append(customers, vrp.Customer{Node: c.Node, Demand: c.Demand})
	}
	return vrp.Problem{Depot: in.Depot, Customers: customers, Vehicles: in.Vehicles, Capacity: in.Capacity}
}

func (in Instance) Write(w io.Writer) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(in)
}

func ReadFile(path string) (Instance, error) {
	file, err := os.Open(path)
	if err != nil {
		return Instance{}, err
	}
	defer file.Close()
	var in Instance
	err = json.NewDecoder(file).Decode(&in)
	return in, err
}
