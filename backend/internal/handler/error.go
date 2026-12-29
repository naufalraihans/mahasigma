package handler

import (
	"encoding/json"
	"net/http"

	api "mahasigma/backend/internal/dto/oapi"
)

// Error response types come from the OpenAPI contract.
type ErrorDetail = api.ErrorDetail
type ErrorEnvelope = api.Error
type ErrorResponse = api.ErrorResponse

// WriteError sends a JSON API error response, optionally including field details.
func WriteError(w http.ResponseWriter, status int, code, message string, details ...ErrorDetail) error {
	errorValue := api.Error{Code: code, Message: message}
	if len(details) > 0 {
		copiedDetails := append([]api.ErrorDetail(nil), details...)
		errorValue.Details = &copiedDetails
	}
	response := api.ErrorResponse{Error: errorValue}

	body, err := json.Marshal(response)
	if err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
