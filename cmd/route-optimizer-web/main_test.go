package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"go-route-optimizer/internal/graph"
)

func TestOptimizeHandlerReturnsClosedTour(t *testing.T) {
	mapData, err := os.ReadFile("../../web/demo.osm")
	if err != nil {
		t.Fatal(err)
	}
	body := new(bytes.Buffer)
	form := multipart.NewWriter(body)
	mapPart, err := form.CreateFormFile("map", "demo.osm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mapPart.Write(mapData); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"depot":       "101",
		"stops":       "102,103,104,105",
		"improvement": "2-opt",
	} {
		if err := form.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/optimize", body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response := httptest.NewRecorder()
	optimizeHandler(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", response.Code, response.Body.String())
	}
	var result optimizeResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Order) != 6 || result.Order[0] != graph.NodeID(101) || result.Order[len(result.Order)-1] != graph.NodeID(101) {
		t.Fatalf("expected a closed tour through four deliveries, got %v", result.Order)
	}
	if result.DistanceMeters <= 0 || len(result.Points) != len(result.Order) {
		t.Fatalf("unexpected route response: %+v", result)
	}
}
