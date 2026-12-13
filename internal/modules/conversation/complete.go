package conversation

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
)

const (
	// The app waits 120 seconds for a reply. A second model call is made only
	// when the first one left room for it.
	continueWithin      = 60 * time.Second
	continuationTimeout = 45 * time.Second
)

const continueInstruction = "Your reply was cut off at the length limit. Continue it from where it stops. " +
	"Do not repeat what you already wrote, do not greet or apologise, keep the same language, and finish briefly."

// completedReply is a model reply that does not stop mid-sentence.
type completedReply struct {
	Content string
	Model   string
	Usage   ai.Usage
	// HitLimit is true when the first call ran out of output tokens.
	HitLimit bool
	// Cut is true when the reply is still incomplete and says so to the user.
	Cut bool
}

// completeReply generates a reply and never hands back one that the output
// limit cut off unnoticed: it asks the model to continue once, and when that is
// not possible it drops the broken tail and tells the user.
func completeReply(
	ctx context.Context,
	llm ai.LLMProvider,
	request ai.GenerateRequest,
	language string,
	within time.Duration,
) (*completedReply, error) {
	started := time.Now()
	first, err := llm.Generate(ctx, request)
	// The whole limit can go to reasoning and leave no text to continue from.
	if errors.Is(err, ai.ErrOutputLimit) && time.Since(started) < within {
		request.MaxTokens *= 2
		first, err = llm.Generate(ctx, request)
	}
	if err != nil {
		return nil, err
	}
	reply := &completedReply{Content: first.Content, Model: first.Model, Usage: first.Usage}
	if first.FinishReason != ai.FinishReasonLength {
		return reply, nil
	}
	reply.HitLimit = true
	reply.Cut = true
	kept, separator := trimBrokenTail(first.Content)
	reply.Content = kept

	if time.Since(started) < within {
		next := request
		next.Messages = append(append([]ai.Message(nil), request.Messages...),
			ai.Message{Role: ai.RoleAssistant, Content: kept},
			ai.Message{Role: ai.RoleUser, Content: continueInstruction},
		)
		nextCtx, cancel := context.WithTimeout(ctx, continuationTimeout)
		defer cancel()
		// A failed continuation is not a failed reply: the first part stands.
		if more, err := llm.Generate(nextCtx, next); err == nil {
			reply.Usage.InputTokens += more.Usage.InputTokens
			reply.Usage.OutputTokens += more.Usage.OutputTokens
			rest := strings.TrimSpace(more.Content)
			reply.Cut = more.FinishReason == ai.FinishReasonLength
			if reply.Cut {
				rest, _ = trimBrokenTail(rest)
			}
			reply.Content = kept + separator + rest
		}
	}

	if reply.Cut {
		reply.Content += "\n\n" + cutNotice(language)
	}
	return reply, nil
}

func cutNotice(language string) string {
	if strings.HasPrefix(strings.ToLower(language), "en") {
		return `My reply got too long and was cut here. Send "continue" for the rest.`
	}
	return `Jawabanku kepanjangan dan terpotong di sini. Balas "lanjutkan" untuk sisanya.`
}

// trimBrokenTail removes the unfinished end of a reply: back to the last
// finished sentence in the last line, or else the whole last line. The second
// value is what belongs between the kept text and its continuation.
func trimBrokenTail(text string) (string, string) {
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	if endsSentence(text) {
		return text, "\n\n"
	}
	lineStart := strings.LastIndexByte(text, '\n') + 1
	line := text[lineStart:]
	for index := len(line) - 2; index > 0; index-- {
		if line[index+1] != ' ' || !strings.ContainsRune(".!?", rune(line[index])) {
			continue
		}
		// "3. Body" is a list number, not the end of a sentence.
		previous, _ := utf8.DecodeLastRuneInString(line[:index])
		if unicode.IsDigit(previous) {
			continue
		}
		return text[:lineStart+index+1], " "
	}
	if kept := strings.TrimRightFunc(text[:lineStart], unicode.IsSpace); kept != "" {
		return kept, "\n\n"
	}
	// One unbroken sentence: better shown as it is than as nothing.
	return text, " "
}

func endsSentence(text string) bool {
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(text, `"')*_`))
	return strings.ContainsRune(".!?…", last)
}
