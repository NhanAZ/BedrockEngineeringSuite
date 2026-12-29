package bedrock

import "fmt"

// WorldLimitError identifies a reconstruction bound that prevented export.
// Observed and Limit use the unit named in Unit.
type WorldLimitError struct {
	Resource string `json:"resource"`
	Limit    int64  `json:"limit"`
	Observed int64  `json:"observed"`
	Unit     string `json:"unit"`
}

func (e *WorldLimitError) Error() string {
	return fmt.Sprintf("world %s exceeds limit of %d %s (observed %d); narrow the selection", e.Resource, e.Limit, e.Unit, e.Observed)
}

func worldLimit(resource string, observed, limit int64, unit string) error {
	return &WorldLimitError{Resource: resource, Limit: limit, Observed: observed, Unit: unit}
}
