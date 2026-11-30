package evaluation

import (
	"encoding/csv"
	"io"
	"strconv"

	"go-route-optimizer/internal/graph"
)

// row est implémenté par chaque type de ligne exportable.
type row interface {
	header() []string
	record() []string
}

// WriteCSV écrit un en-tête puis une ligne par résultat. Les nombres utilisent
// le point décimal, les durées sont en microsecondes et les distances en mètres.
func WriteCSV[R row](w io.Writer, rows []R) error {
	writer := csv.NewWriter(w)
	var zero R
	if err := writer.Write(zero.header()); err != nil {
		return err
	}
	for _, r := range rows {
		if err := writer.Write(r.record()); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func itoa(value int) string        { return strconv.Itoa(value) }
func id(value graph.NodeID) string { return strconv.FormatInt(int64(value), 10) }
func ftoa(value float64) string    { return strconv.FormatFloat(value, 'f', 3, 64) }
