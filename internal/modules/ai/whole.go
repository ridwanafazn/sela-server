package ai

import (
	"context"
	"errors"
)

// FinishReasonLength is the finish reason of an answer the output limit cut.
const FinishReasonLength = "length"

// GenerateWhole is Generate for an answer that is useless cut off, such as
// JSON or a stored summary. When the output limit cuts it, it asks once more
// with twice the room and then gives up with ErrOutputLimit. The returned usage
// covers both attempts.
func GenerateWhole(ctx context.Context, llm LLMProvider, request GenerateRequest) (*GenerateResponse, error) {
	var spent Usage
	for attempt := 0; attempt < 2; attempt++ {
		response, err := llm.Generate(ctx, request)
		switch {
		case errors.Is(err, ErrOutputLimit):
		case err != nil:
			return nil, err
		default:
			spent.InputTokens += response.Usage.InputTokens
			spent.OutputTokens += response.Usage.OutputTokens
			if response.FinishReason != FinishReasonLength {
				response.Usage = spent
				return response, nil
			}
		}
		request.MaxTokens *= 2
	}
	return nil, ErrOutputLimit
}
