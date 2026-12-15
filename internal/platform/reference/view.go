package reference

import (
	"regexp"
	"strings"
)

const maxTermWords = 5

var termShape = regexp.MustCompile(`^[a-z][a-z \-]{2,59}$`)

// View is a reference as the API shows it, without the summary.
type View struct {
	Title   string `json:"title"`
	Authors string `json:"authors,omitempty"`
	Year    int    `json:"year,omitempty"`
	URL     string `json:"url"`
}

// Views drops the summaries.
func Views(found []Reference) []View {
	views := make([]View, 0, len(found))
	for _, item := range found {
		views = append(views, View{Title: item.Title, Authors: item.Authors, Year: item.Year, URL: item.URL})
	}
	return views
}

// CleanTerm returns a model's answer when it is a plain concept name, and ""
// otherwise. The term is the only text that leaves for the search.
func CleanTerm(answer string) string {
	term := strings.ReplaceAll(strings.Trim(strings.TrimSpace(answer), `"'.`), "–", "-")
	term = strings.ToLower(term)
	if term == "none" || !termShape.MatchString(term) || len(strings.Fields(term)) > maxTermWords {
		return ""
	}
	return term
}
