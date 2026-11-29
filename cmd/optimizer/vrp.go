package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"

	"go-route-optimizer/internal/distance"
	"go-route-optimizer/internal/evaluation"
	"go-route-optimizer/internal/graph"
	"go-route-optimizer/internal/vrp"
)

type vrpRoute struct {
	Vehicle  int            `json:"vehicle"`
	Order    []graph.NodeID `json:"order"`
	Load     int            `json:"load"`
	Distance float64        `json:"distance_m"`
}

type vrpOutput struct {
	Map           string          `json:"map"`
	Depot         resolvedPoint   `json:"depot"`
	Customers     []resolvedPoint `json:"customers"`
	Demands       []int           `json:"demands"`
	TotalDemand   int             `json:"total_demand"`
	Vehicles      int             `json:"vehicles"` // 0 = pas de limite
	Capacity      int             `json:"capacity"`
	Improve       string          `json:"improve"`
	Status        string          `json:"status"` // feasible | infeasible
	Reason        string          `json:"reason,omitempty"`
	Routes        []vrpRoute      `json:"routes"`
	TotalDistance float64         `json:"total_distance_m"`
	VehiclesUsed  int             `json:"vehicles_used"`
	ImportMs      float64         `json:"import_ms"`
	MatrixMs      float64         `json:"matrix_ms"`
	SolveMs       float64         `json:"solve_ms"`
}

func runVRP(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("vrp", flag.ContinueOnError)
	var input tripInput
	input.register(flags, "customers", `customers with demands: "id:demand,..." or "lat,lon:demand; ..." (demand defaults to 1)`)
	vehicles := flags.Int("vehicles", -1, "number of vehicles, 0 = unlimited (default: from -instance, else 0)")
	capacity := flags.Int("capacity", 0, "capacity of each vehicle (required unless given by -instance)")
	improve := flags.String("improve", "none", "none or local-search (2-opt + Or-opt inside each route)")
	asJSON := flags.Bool("json", false, "print the result as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *improve != "none" && *improve != "local-search" {
		return fmt.Errorf("-improve must be none or local-search, got %q", *improve)
	}
	in, err := input.load()
	if err != nil {
		return err
	}

	var customerSpecs []pointSpec
	var demands []int
	if input.stops != "" {
		if customerSpecs, demands, err = parseCustomers(input.stops); err != nil {
			return fmt.Errorf("-customers: %w", err)
		}
	} else {
		for _, c := range in.Customers {
			customerSpecs = append(customerSpecs, pointSpec{raw: strconv.FormatInt(int64(c.Node), 10), node: c.Node})
			demands = append(demands, c.Demand)
		}
	}
	if *vehicles < 0 {
		*vehicles = 0
		if in != nil {
			*vehicles = in.Vehicles
		}
	}
	if *capacity == 0 && in != nil {
		*capacity = in.Capacity
	}
	if *capacity <= 0 {
		return errors.New("-capacity must be a positive integer")
	}
	if len(customerSpecs) == 0 {
		return errors.New("at least one customer is required")
	}
	depotSpec, err := parsePoint(input.depot)
	if err != nil {
		return fmt.Errorf("-depot: %w", err)
	}

	network, importTime, err := loadMap(input.mapPath)
	if err != nil {
		return err
	}
	depot, customers, err := resolveDistinct(network, depotSpec, customerSpecs)
	if err != nil {
		return err
	}
	problem := vrp.Problem{Depot: depot.Node, Vehicles: *vehicles, Capacity: *capacity}
	nodes := []graph.NodeID{depot.Node}
	output := vrpOutput{
		Map: input.mapPath, Depot: depot, Customers: customers, Demands: demands,
		Vehicles: *vehicles, Capacity: *capacity, Improve: *improve, ImportMs: ms(importTime),
	}
	for i, c := range customers {
		problem.Customers = append(problem.Customers, vrp.Customer{Node: c.Node, Demand: demands[i]})
		nodes = append(nodes, c.Node)
		output.TotalDemand += demands[i]
	}

	start := time.Now()
	matrix, err := distance.Compute(network, nodes)
	if err != nil {
		return err
	}
	output.MatrixMs = ms(time.Since(start))

	start = time.Now()
	solution, solveErr := vrp.ClarkeWright(matrix, problem)
	if solveErr != nil && !errors.Is(solveErr, vrp.ErrInfeasible) {
		return solveErr
	}
	if *improve == "local-search" && len(solution.Routes) > 0 {
		if solution, err = evaluation.ImproveRoutes(matrix, solution); err != nil {
			return err
		}
	}
	output.SolveMs = ms(time.Since(start))

	output.Status = "feasible"
	if solveErr != nil {
		output.Status, output.Reason = "infeasible", solveErr.Error()
	} else if err := evaluation.CheckVRP(matrix, problem, solution); err != nil {
		return fmt.Errorf("internal error, invalid solution: %w", err)
	}
	for i, r := range solution.Routes {
		output.Routes = append(output.Routes, vrpRoute{Vehicle: i + 1, Order: r.Order, Load: r.Load, Distance: r.Distance})
	}
	output.TotalDistance, output.VehiclesUsed = solution.TotalDistance, solution.VehiclesUsed

	if err := printVRP(out, output, *asJSON); err != nil {
		return err
	}
	if solveErr != nil {
		return fmt.Errorf("%w: %v", errUnreachable, solveErr)
	}
	return nil
}

func printVRP(out io.Writer, o vrpOutput, asJSON bool) error {
	if asJSON {
		return writeJSON(out, o)
	}
	fleet := "unlimited"
	if o.Vehicles > 0 {
		fleet = strconv.Itoa(o.Vehicles)
	}
	fmt.Fprintf(out, "Depot     : %s\n", describePoint(o.Depot))
	fmt.Fprintf(out, "Customers : %d, total demand %d\n", len(o.Customers), o.TotalDemand)
	fmt.Fprintf(out, "Fleet     : %s vehicles, capacity %d\n", fleet, o.Capacity)
	fmt.Fprintf(out, "Method    : clarke-wright")
	if o.Improve != "none" {
		fmt.Fprintf(out, " + %s", o.Improve)
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Status    : %s\n", o.Status)
	if o.Reason != "" {
		fmt.Fprintf(out, "Reason    : %s\n", o.Reason)
	}
	for _, r := range o.Routes {
		fmt.Fprintf(out, "Vehicle %-2d: load %d/%d, %.1f m\n            %s\n", r.Vehicle, r.Load, o.Capacity, r.Distance, formatPath(r.Order, true))
	}
	if len(o.Routes) > 0 {
		fmt.Fprintf(out, "Total     : %.1f m, %d vehicles used\n", o.TotalDistance, o.VehiclesUsed)
	}
	fmt.Fprintf(out, "Time      : matrix %.1f ms, solve %.3f ms (map import %.0f ms)\n", o.MatrixMs, o.SolveMs, o.ImportMs)
	return nil
}
