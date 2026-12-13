// Package ai defines provider-independent language and embedding interfaces.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Message roles.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message is one conversation turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// GenerateRequest is a provider-independent generation request.
type GenerateRequest struct {
	Model           string
	System          string
	Messages        []Message
	Temperature     float64
	MaxTokens       int
	ResponseSchema  json.RawMessage
	SessionID       string
	ReasoningEffort string
}

// Usage records token consumption.
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// GenerateResponse is a provider-independent generation result.
type GenerateResponse struct {
	Content      string
	Model        string
	FinishReason string
	Usage        Usage
}

// LLMProvider generates text.
type LLMProvider interface {
	Generate(ctx context.Context, request GenerateRequest) (*GenerateResponse, error)
}

// EmbeddingRequest is a provider-independent embedding request.
type EmbeddingRequest struct {
	Model string
	Texts []string
}

// EmbeddingResponse is a provider-independent embedding result.
type EmbeddingResponse struct {
	Model      string
	Embeddings [][]float32
	Usage      Usage
}

// EmbeddingProvider generates embeddings.
type EmbeddingProvider interface {
	Embed(ctx context.Context, request EmbeddingRequest) (*EmbeddingResponse, error)
}

// Provider error categories. Callers map these to safe API errors.
var (
	ErrInvalidRequest  = errors.New("ai: invalid request")
	ErrAuthentication  = errors.New("ai: authentication failed")
	ErrRateLimited     = errors.New("ai: rate limited")
	ErrUnavailable     = errors.New("ai: provider unavailable")
	ErrTimeout         = errors.New("ai: provider timeout")
	ErrInvalidResponse = errors.New("ai: invalid provider response")
	// ErrOutputLimit means the model used up MaxTokens and left nothing usable.
	ErrOutputLimit       = fmt.Errorf("%w: output limit reached", ErrInvalidResponse)
	ErrDimensionMismatch = errors.New("ai: embedding dimension mismatch")
)

// Retryable reports whether the error category is transient.
func Retryable(err error) bool {
	return errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout)
}

// ErrorCategory returns a stable, non-sensitive label for usage records.
func ErrorCategory(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrAuthentication):
		return "authentication"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrTimeout):
		return "timeout"
	case errors.Is(err, ErrUnavailable):
		return "unavailable"
	case errors.Is(err, ErrOutputLimit):
		return "output_limit"
	case errors.Is(err, ErrInvalidResponse):
		return "invalid_response"
	case errors.Is(err, ErrDimensionMismatch):
		return "dimension_mismatch"
	case errors.Is(err, ErrInvalidRequest):
		return "invalid_request"
	case errors.Is(err, ErrCircuitOpen):
		return "circuit_open"
	case errors.Is(err, ErrRetryBudget):
		return "retry_budget_exhausted"
	default:
		return "unknown"
	}
}
