package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"warden/internal/localuser"

	"warden/services/settings/internal/database"
	"warden/services/settings/internal/events"
	"warden/services/settings/internal/mergepatch"
	"warden/services/settings/internal/sections"
)

var errSchemaMissing = errors.New("schema row missing")

type conflictError struct {
	schema int
	rev    int64
}

func (e *conflictError) Error() string {
	return "rev conflict"
}

type docResponse struct {
	Schema    int            `json:"schema"`
	Rev       int64          `json:"rev"`
	Data      map[string]any `json:"data"`
	UpdatedAt *time.Time     `json:"updated_at"`
}

type writeResponse struct {
	Schema    int        `json:"schema"`
	Rev       int64      `json:"rev"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type patchRequest struct {
	Schema int             `json:"schema"`
	Patch  json.RawMessage `json:"patch"`
}

type putRequest struct {
	Schema  int             `json:"schema"`
	BaseRev *int64          `json:"base_rev"`
	Data    json.RawMessage `json:"data"`
}

func toWriteResponse(doc database.Doc) writeResponse {
	resp := writeResponse{Schema: doc.Schema, Rev: doc.Rev}
	if doc.Rev > 0 {
		resp.UpdatedAt = &doc.UpdatedAt
	}
	return resp
}

func parseSchema(raw string) (int, bool) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	schema, ok := parseSchema(r.URL.Query().Get("schema"))
	if !ok {
		writeError(w, http.StatusBadRequest, "schema must be a positive integer")
		return
	}
	userID := localuser.ID
	doc, found, err := h.settings.Latest(r.Context(), userID, schema)
	if err != nil {
		slog.Error("get settings", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, docResponse{Schema: schema, Data: map[string]any{}})
		return
	}
	writeJSON(w, http.StatusOK, docResponse{Schema: doc.Schema, Rev: doc.Rev, Data: doc.Data, UpdatedAt: &doc.UpdatedAt})
}

func (h *Handler) patchSettings(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req patchRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBodyError(w, err)
		return
	}
	if req.Schema < 1 {
		writeError(w, http.StatusBadRequest, "schema must be a positive integer")
		return
	}
	patch, err := mergepatch.DecodeObject(req.Patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, "patch must be a json object")
		return
	}

	doc, changed, err := h.settings.Mutate(r.Context(), userID, req.Schema, database.ReasonWrite, func(cur database.Doc, exists, otherSchemas bool) (map[string]any, error) {
		if !exists && otherSchemas {
			return nil, errSchemaMissing
		}
		prev := mergepatch.Clone(cur.Data).(map[string]any)
		next, _ := mergepatch.Apply(cur.Data, patch).(map[string]any)
		if err := sections.Validate(prev, next); err != nil {
			return nil, err
		}
		return next, nil
	})
	if err != nil {
		h.writeMutateError(w, userID.String(), err)
		return
	}
	h.publishDoc(userID.String(), doc, changed, clientID(r))
	writeJSON(w, http.StatusOK, toWriteResponse(doc))
}

func (h *Handler) putSettings(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req putRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBodyError(w, err)
		return
	}
	if req.Schema < 1 {
		writeError(w, http.StatusBadRequest, "schema must be a positive integer")
		return
	}
	if req.BaseRev == nil {
		writeError(w, http.StatusBadRequest, "base_rev is required")
		return
	}
	data, err := mergepatch.DecodeObject(req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "data must be a json object")
		return
	}

	doc, changed, err := h.settings.Mutate(r.Context(), userID, req.Schema, database.ReasonWrite, func(cur database.Doc, exists, _ bool) (map[string]any, error) {
		if cur.Rev != *req.BaseRev {
			return nil, &conflictError{schema: req.Schema, rev: cur.Rev}
		}
		if err := sections.Validate(cur.Data, data); err != nil {
			return nil, err
		}
		return data, nil
	})
	if err != nil {
		h.writeMutateError(w, userID.String(), err)
		return
	}
	h.publishDoc(userID.String(), doc, changed, clientID(r))
	writeJSON(w, http.StatusOK, toWriteResponse(doc))
}

func (h *Handler) publishDoc(userID string, doc database.Doc, changed []string, origin string) {
	if len(changed) == 0 {
		return
	}
	h.events.SettingsUpdated(events.SettingsUpdated{
		UserID:   userID,
		Kind:     events.KindDoc,
		Schema:   doc.Schema,
		Rev:      doc.Rev,
		Origin:   origin,
		Sections: changed,
	})
}

func (h *Handler) writeMutateError(w http.ResponseWriter, userID string, err error) {
	var verr *sections.ValidationError
	var cerr *conflictError
	switch {
	case errors.Is(err, errSchemaMissing):
		writeCodedError(w, http.StatusConflict, "SCHEMA_MISSING", "settings exist only in another schema")
	case errors.As(err, &cerr):
		writeJSON(w, http.StatusConflict, struct {
			Code   string `json:"code"`
			Schema int    `json:"schema"`
			Rev    int64  `json:"rev"`
		}{Code: "REV_CONFLICT", Schema: cerr.schema, Rev: cerr.rev})
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, verr.Message)
	case errors.Is(err, database.ErrDocTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "settings document too large")
	default:
		slog.Error("write settings", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeBodyError(w http.ResponseWriter, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid request body")
}
