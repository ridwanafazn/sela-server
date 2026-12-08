package ai

import (
	"context"
	"fmt"

	"golang.org/x/oauth2/google"

	"github.com/ridwanafazn/sela-server/internal/config"
)

const cloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"

// NewLLM builds the configured language provider.
func NewLLM(cfg config.AI) (LLMProvider, error) {
	switch cfg.Provider {
	case "fake":
		return NewFakeLLM(), nil
	case "openai":
		provider := NewOpenAILLM(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Timeout, cfg.MaxRetries)
		provider.WithResilience(cfg.CircuitFailureThreshold, cfg.CircuitOpenDuration, cfg.RetryBudgetPerMinute)
		return provider, nil
	default:
		return nil, fmt.Errorf("unsupported AI provider %q", cfg.Provider)
	}
}

// NewEmbedding builds the configured embedding provider.
func NewEmbedding(ctx context.Context, cfg config.AI) (EmbeddingProvider, error) {
	switch cfg.EmbeddingProvider {
	case "fake":
		return NewFakeEmbedding(cfg.EmbeddingDimension), nil
	case "openai":
		provider := NewOpenAIEmbedding(
			cfg.EmbeddingBaseURL,
			cfg.EmbeddingAPIKey,
			cfg.EmbeddingModel,
			cfg.EmbeddingDimension,
			cfg.EmbeddingTimeout,
			cfg.MaxRetries,
		)
		provider.WithEmbeddingOptions(cfg.EmbeddingSendDimensions, cfg.EmbeddingDenyDataCollection)
		provider.WithResilience(cfg.CircuitFailureThreshold, cfg.CircuitOpenDuration, cfg.RetryBudgetPerMinute)
		return provider, nil
	case "vertex":
		tokens, err := google.DefaultTokenSource(ctx, cloudPlatformScope)
		if err != nil {
			return nil, fmt.Errorf("create Vertex AI token source: %w", err)
		}
		provider := NewVertexEmbedding(
			cfg.VertexProjectID,
			cfg.VertexRegion,
			cfg.VertexEmbeddingModel,
			cfg.VertexBaseURL,
			cfg.EmbeddingDimension,
			tokens,
			cfg.EmbeddingTimeout,
			cfg.MaxRetries,
		)
		provider.WithResilience(cfg.CircuitFailureThreshold, cfg.CircuitOpenDuration, cfg.RetryBudgetPerMinute)
		return provider, nil
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", cfg.EmbeddingProvider)
	}
}
