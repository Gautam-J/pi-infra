package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Gautam-J/chess-review/internal/analysis"
	"github.com/Gautam-J/chess-review/internal/store"
)

// readAnalysis turns a pasted PGN or FEN into trees. It stores nothing.
func (a *api) readAnalysis(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &b) {
		return
	}
	found, err := analysis.Read(b.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(found) > maxGames {
		writeError(w, http.StatusBadRequest, "500 games at once is the limit")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": found})
}

func (a *api) analyses(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.Analyses(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []store.AnalysisRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"analyses": list})
}

func (a *api) analysis(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	x, err := a.Store.Analysis(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, x)
}

// saved reads an analysis that the app sends, and checks it.
type saved struct {
	Name    string        `json:"name"`
	Doc     *analysis.Doc `json:"doc"`
	Version int           `json:"version"`
	raw     json.RawMessage
}

func decodeAnalysis(w http.ResponseWriter, r *http.Request) (*saved, bool) {
	var b saved
	if !decode(w, r, &b) {
		return nil, false
	}
	if b.Name = strings.Join(strings.Fields(b.Name), " "); b.Name == "" || len(b.Name) > 300 {
		writeError(w, http.StatusBadRequest, "give it a name of up to 300 letters")
		return nil, false
	}
	if b.Doc == nil {
		writeError(w, http.StatusBadRequest, "the analysis is empty")
		return nil, false
	}
	if err := b.Doc.Check(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	var err error
	if b.raw, err = json.Marshal(b.Doc); err != nil {
		fail(w, err)
		return nil, false
	}
	return &b, true
}

func (a *api) addAnalysis(w http.ResponseWriter, r *http.Request) {
	b, ok := decodeAnalysis(w, r)
	if !ok {
		return
	}
	id, err := a.Store.AddAnalysis(r.Context(), b.Name, b.raw, b.Doc.Here())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "version": 1})
}

func (a *api) saveAnalysis(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	b, ok := decodeAnalysis(w, r)
	if !ok {
		return
	}
	version, err := a.Store.SaveAnalysis(r.Context(), id, b.Name, b.raw, b.Doc.Here(), max(0, b.Version))
	if errors.Is(err, store.ErrChanged) {
		writeError(w, http.StatusConflict, "You saved this analysis on another device after you opened it here.")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "version": version})
}

func (a *api) deleteAnalysis(w http.ResponseWriter, r *http.Request) {
	id, ok := gameID(w, r)
	if !ok {
		return
	}
	if err := a.Store.DeleteAnalysis(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}
