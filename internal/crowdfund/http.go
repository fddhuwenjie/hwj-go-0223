package crowdfund

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

type HTTPHandler struct{ service *Service }

func NewHTTPHandler(service *Service) http.Handler { return &HTTPHandler{service: service} }

func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if path == "projects" && r.Method == http.MethodPost {
		h.createProject(w, r)
		return
	}
	if len(parts) == 2 && parts[0] == "projects" && r.Method == http.MethodGet {
		h.getProject(w, parts[1])
		return
	}
	if len(parts) == 3 && parts[0] == "projects" && r.Method == http.MethodPost {
		switch parts[2] {
		case "pledges":
			h.adjustPledge(w, r, parts[1])
		case "withdrawals":
			h.withdraw(w, r, parts[1])
		case "settlement":
			h.settle(w, r, parts[1])
		default:
			writeError(w, http.StatusNotFound, "not_found")
		}
		return
	}
	writeError(w, http.StatusNotFound, "not_found")
}

func (h *HTTPHandler) createProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ProjectID   string    `json:"project_id"`
		TargetCents int64     `json:"target_cents"`
		Deadline    time.Time `json:"deadline"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.CreateProject(input.ProjectID, input.TargetCents, input.Deadline)
	writeResult(w, http.StatusCreated, value, err)
}

func (h *HTTPHandler) adjustPledge(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		UserID     string `json:"user_id"`
		RequestID  string `json:"request_id"`
		DeltaCents int64  `json:"delta_cents"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.AdjustPledge(projectID, input.UserID, input.RequestID, input.DeltaCents)
	writeResult(w, http.StatusOK, value, err)
}

func (h *HTTPHandler) withdraw(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		UserID    string `json:"user_id"`
		RequestID string `json:"request_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.Withdraw(projectID, input.UserID, input.RequestID)
	writeResult(w, http.StatusOK, value, err)
}

func (h *HTTPHandler) settle(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		RequestID string `json:"request_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.Settle(projectID, input.RequestID)
	writeResult(w, http.StatusOK, value, err)
}

func (h *HTTPHandler) getProject(w http.ResponseWriter, projectID string) {
	value, err := h.service.GetProject(projectID)
	writeResult(w, http.StatusOK, value, err)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func writeResult(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(w, http.StatusBadRequest, errorCode(err))
	case errors.Is(err, ErrProjectNotFound):
		writeError(w, http.StatusNotFound, errorCode(err))
	case errors.Is(err, ErrAlreadyExists), errors.Is(err, ErrDeadlinePassed), errors.Is(err, ErrDeadlineNotReached), errors.Is(err, ErrProjectSettled), errors.Is(err, ErrInsufficientPledge), errors.Is(err, ErrIdempotencyConflict):
		writeError(w, http.StatusConflict, errorCode(err))
	default:
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return "invalid_input"
	case errors.Is(err, ErrProjectNotFound):
		return "project_not_found"
	case errors.Is(err, ErrAlreadyExists):
		return "already_exists"
	case errors.Is(err, ErrDeadlinePassed):
		return "deadline_passed"
	case errors.Is(err, ErrDeadlineNotReached):
		return "deadline_not_reached"
	case errors.Is(err, ErrProjectSettled):
		return "project_settled"
	case errors.Is(err, ErrInsufficientPledge):
		return "insufficient_pledge"
	case errors.Is(err, ErrIdempotencyConflict):
		return "idempotency_conflict"
	default:
		return "internal_error"
	}
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
