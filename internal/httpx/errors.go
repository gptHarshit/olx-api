package httpx

import (
	"encoding/json"
	"net/http"
)

type Code struct {
	value string
}

func (c Code) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.value)
}

var (
	CodeInvalidID        = Code{value: "invalid_id"}
	CodeNotFound         = Code{value: "not_found"}
	CodeInternalError    = Code{value: "internal_error"}
	CodeMalformedJSON    = Code{value: "malformed_json"}
	CodeValidationFailed = Code{value: "validation_failed"}
	CodeUnauthenticated  = Code{value: "unauthenticated"}
	CodeForbidden        = Code{value: "forbidden"}
	CodeConflict         = Code{value: "conflict"}
	CodeRateLimited      = Code{value: "rate_limited"}
)

type ErrorEnvolop struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func Error(w http.ResponseWriter, message string, status int, code Code) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorEnvolop{Error: errorPayload{
		Code:    code,
		Message: message,
	}})
}

func ValidationError(w http.ResponseWriter, message string, status int, code Code, field string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorEnvolop{Error: errorPayload{
		Code:    code,
		Message: message,
		Field:   field,
	}})
}
