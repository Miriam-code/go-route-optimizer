// Package evaluation compare les algorithmes (temps de calcul, qualité des
// solutions, validité) et exporte les résultats en CSV.
package evaluation

import (
	"errors"
	"sort"
	"time"
)

// Median renvoie la médiane d'une série de durées (0 si la série est vide).
func Median(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// Measure exécute run `repeats` fois et renvoie la durée médiane. La médiane
// est moins sensible que la moyenne aux pics ponctuels (ramasse-miettes,
// autres processus). La première erreur interrompt la mesure.
func Measure(repeats int, run func() error) (time.Duration, error) {
	if repeats < 1 {
		return 0, errors.New("repeats must be at least 1")
	}
	durations := make([]time.Duration, 0, repeats)
	for range repeats {
		start := time.Now()
		if err := run(); err != nil {
			return 0, err
		}
		durations = append(durations, time.Since(start))
	}
	return Median(durations), nil
}

// micros convertit une durée en microsecondes pour les CSV.
func micros(d time.Duration) float64 {
	return float64(d.Nanoseconds()) / 1e3
}
