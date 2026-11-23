// Package pgvector formats vectors for PostgreSQL pgvector parameters.
package pgvector

import (
	"strconv"
	"strings"
)

// Format renders a float32 vector in pgvector's text input form.
func Format(values []float32) string {
	var builder strings.Builder
	builder.Grow(len(values) * 12)
	builder.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.FormatFloat(float64(value), 'f', -1, 32))
	}
	builder.WriteByte(']')
	return builder.String()
}
