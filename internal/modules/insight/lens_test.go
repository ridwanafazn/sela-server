package insight

import (
	"context"
	"strings"
	"testing"

	"github.com/ridwanafazn/sela-server/internal/modules/ai"
	"github.com/ridwanafazn/sela-server/internal/platform/reference"
)

type lensLLM struct{ answers []string }

func (l *lensLLM) Generate(context.Context, ai.GenerateRequest) (*ai.GenerateResponse, error) {
	answer := l.answers[0]
	l.answers = l.answers[1:]
	return &ai.GenerateResponse{Content: answer, Model: "fake"}, nil
}

type lensFinder struct{ terms []string }

func (f *lensFinder) Find(_ context.Context, term string) []reference.Reference {
	f.terms = append(f.terms, term)
	return []reference.Reference{{Title: "A work", URL: "https://openalex.org/W1", Summary: "s"}}
}

func TestLensNamesATheoryOnlyWhenSafeAndFitting(t *testing.T) {
	output := &insightOutput{Summary: "Sering begadang.", Interpretation: "Mungkin waktu untuk diri sendiri."}
	calm := []SourceRecord{{Content: "Begadang lagi."}}
	run := func(sources []SourceRecord, answers ...string) (*LensView, *lensFinder) {
		finder := &lensFinder{}
		service := NewGenerationService(nil, &lensLLM{answers: answers}, "fake", "fake", nil, nil).WithReferences(finder)
		return decodeLens(service.lens(context.Background(), "job", "user", "id", output, sources)), finder
	}

	lens, finder := run(calm, "bedtime procrastination", "Bedtime procrastination: menunda tidur.")
	if lens == nil || !strings.HasPrefix(lens.Text, "Bedtime") || len(lens.References) != 1 {
		t.Fatalf("lens = %+v", lens)
	}
	if len(finder.terms) != 1 || finder.terms[0] != "bedtime procrastination" {
		t.Errorf("searched %q", finder.terms)
	}
	if lens, _ := run(calm, "bedtime procrastination", "none"); lens != nil {
		t.Errorf("unfit material gave %+v", lens)
	}
	if lens, finder := run(calm, "none"); lens != nil || len(finder.terms) != 0 {
		t.Errorf("no concept: %+v, %q", lens, finder.terms)
	}
	risk := []SourceRecord{{Content: "Aku pengen mati aja."}}
	if lens, finder := run(risk); lens != nil || len(finder.terms) != 0 {
		t.Errorf("writing with risk was looked up: %+v", lens)
	}
}
