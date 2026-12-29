package viewer

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

// ProxyPass reception IDs are scoped to the source player session. An
// imported source file is the available session boundary. Keep direction and
// any additional recorded connection scope distinct as well.
type proxyCorrelationKey struct {
	origin      uint64
	session     string
	connection  string
	hop         int
	direction   capture.Direction
	correlation int64
}

func importedProxyCorrelation(event capture.Event) *proxyCorrelationKey {
	if event.ParentSequence == nil || *event.ParentSequence == 0 ||
		(event.Kind != "packet.raw" && event.Kind != "packet.decode_error") ||
		(event.Direction != capture.DirectionClientToServer && event.Direction != capture.DirectionServerToClient) ||
		(event.Stage != "RECEIVED" && event.Stage != "ENCODED") {
		return nil
	}
	channel := "proxypass.received"
	if event.Stage == "ENCODED" {
		channel = "proxypass.encoded"
	}
	if event.Channel != channel {
		return nil
	}
	var data struct {
		Observation struct {
			Stage       string `json:"stage"`
			Correlation *int64 `json:"correlation"`
		} `json:"observation"`
	}
	if json.Unmarshal(event.Data, &data) != nil || data.Observation.Stage != event.Stage || data.Observation.Correlation == nil {
		return nil
	}
	return &proxyCorrelationKey{origin: *event.ParentSequence, session: event.SessionID,
		connection: event.ConnectionID, hop: event.Hop, direction: event.Direction,
		correlation: *data.Observation.Correlation}
}

type proxyRelatedResponse struct {
	Offset int   `json:"offset"`
	Total  int   `json:"total"`
	Rows   []Row `json:"rows"`
}

func (v *Viewer) serveProxyPassRelated(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	sequence, err := strconv.ParseUint(query.Get("sequence"), 10, 64)
	if err != nil || sequence == 0 {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid event sequence"))
		return
	}
	offset, limit := 0, 50
	if value := query.Get("offset"); value != "" {
		offset, err = strconv.Atoi(value)
		if err != nil || offset < 0 {
			writeAPIError(w, http.StatusBadRequest, errors.New("invalid offset"))
			return
		}
	}
	if value := query.Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			writeAPIError(w, http.StatusBadRequest, errors.New("limit must be between 1 and 100"))
			return
		}
	}
	if err := v.Refresh(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	v.mu.RLock()
	index, ok := v.bySequence[sequence]
	if !ok {
		v.mu.RUnlock()
		writeAPIError(w, http.StatusNotFound, errors.New("event not found"))
		return
	}
	key := v.rows[index].proxyCorrelation
	result := proxyRelatedResponse{Offset: offset, Rows: []Row{}}
	if key != nil && key.correlation != 0 {
		for _, related := range v.proxyCorrelations[*key] {
			if related == sequence {
				continue
			}
			if result.Total >= offset && len(result.Rows) < limit {
				result.Rows = append(result.Rows, v.rows[v.bySequence[related]].Row)
			}
			result.Total++
		}
	}
	v.mu.RUnlock()
	writeJSON(w, http.StatusOK, result)
}
