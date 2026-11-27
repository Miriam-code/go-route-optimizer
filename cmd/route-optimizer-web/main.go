package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/osm"
	"go-route-optimizer/internal/tsp"
)

const (
	maxUploadBytes = 64 << 20
	maxRoutePoints = 200
)

type apiError struct {
	Error string `json:"error"`
}

type routePoint struct {
	ID        graph.NodeID `json:"id"`
	Latitude  float64      `json:"latitude"`
	Longitude float64      `json:"longitude"`
}

type optimizeResponse struct {
	Order          []graph.NodeID `json:"order"`
	DistanceMeters float64        `json:"distanceMeters"`
	Algorithm      string         `json:"algorithm"`
	Points         []routePoint   `json:"points"`
}

func main() {
	webDirectory := os.Getenv("WEB_DIR")
	if webDirectory == "" {
		webDirectory = "web"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /api/optimize", optimizeHandler)
	mux.Handle("/", http.FileServer(http.Dir(webDirectory)))

	address := "127.0.0.1:" + port
	log.Printf("Route Club available at http://%s", address)
	log.Fatal(http.ListenAndServe(address, mux))
}

func optimizeHandler(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxUploadBytes)
	if err := request.ParseMultipartForm(8 << 20); err != nil {
		writeError(writer, http.StatusBadRequest, "Le formulaire ou le fichier OSM est invalide ou trop volumineux.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}

	mapFile, _, err := request.FormFile("map")
	if err != nil {
		writeError(writer, http.StatusBadRequest, "Choisis un fichier OSM XML.")
		return
	}
	defer mapFile.Close()

	depot, err := parseNodeID(request.FormValue("depot"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "L’identifiant du dépôt doit être un entier OSM.")
		return
	}
	stops, err := parseStops(request.FormValue("stops"), depot)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if len(stops)+1 > maxRoutePoints {
		writeError(writer, http.StatusBadRequest, fmt.Sprintf("La tournée est limitée à %d points.", maxRoutePoints))
		return
	}

	network, err := osm.Load(mapFile)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "Import OSM impossible : "+err.Error())
		return
	}
	nodeIDs := append([]graph.NodeID{depot}, stops...)
	matrix, err := distance.Compute(network, nodeIDs)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "Matrice de distances impossible : "+err.Error())
		return
	}
	tour, err := tsp.NearestNeighbor(matrix, depot)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "Aucune tournée complète n’est accessible avec ces points.")
		return
	}

	algorithm := request.FormValue("improvement")
	switch algorithm {
	case "", "none":
		algorithm = "Plus proche voisin"
	case "2-opt":
		tour, err = tsp.TwoOpt(matrix, tour)
		algorithm = "Plus proche voisin + 2-opt"
	case "or-opt":
		tour, err = tsp.OrOpt(matrix, tour)
		algorithm = "Plus proche voisin + Or-opt"
	default:
		writeError(writer, http.StatusBadRequest, "Choix d’amélioration inconnu.")
		return
	}
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "Amélioration de tournée impossible : "+err.Error())
		return
	}

	points := make([]routePoint, 0, len(tour.Order))
	for _, id := range tour.Order {
		node, exists := network.Node(id)
		if !exists {
			writeError(writer, http.StatusInternalServerError, "Un point de tournée est absent du graphe.")
			return
		}
		points = append(points, routePoint{ID: id, Latitude: node.Latitude, Longitude: node.Longitude})
	}
	writeJSON(writer, http.StatusOK, optimizeResponse{
		Order:          tour.Order,
		DistanceMeters: tour.Distance,
		Algorithm:      algorithm,
		Points:         points,
	})
}

func parseNodeID(value string) (graph.NodeID, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, err
	}
	return graph.NodeID(id), nil
}

func parseStops(value string, depot graph.NodeID) ([]graph.NodeID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t' || r == ' '
	})
	seen := map[graph.NodeID]bool{depot: true}
	stops := make([]graph.NodeID, 0, len(parts))
	for _, part := range parts {
		id, err := parseNodeID(part)
		if err != nil {
			return nil, fmt.Errorf("Identifiant de livraison invalide : %q.", part)
		}
		if seen[id] {
			return nil, fmt.Errorf("Le point %d est présent plusieurs fois ou correspond au dépôt.", id)
		}
		seen[id] = true
		stops = append(stops, id)
	}
	return stops, nil
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, apiError{Error: message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
