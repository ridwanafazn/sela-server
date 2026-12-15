package conversation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ridwanafazn/sela-server/internal/shared/age"
	"github.com/ridwanafazn/sela-server/internal/shared/prompttext"
)

// Person is what someone chose to share about themselves with the AI.
type Person struct {
	Gender    *string
	BirthDate *time.Time
	City      *string
}

// AboutPerson returns what the person shared, or nothing unless their own
// switch is on and their context choice allows personal context at all.
func (r *Repository) AboutPerson(ctx context.Context, userID string) (Person, error) {
	var person Person
	err := r.db.WithContext(ctx).Raw(
		`SELECT p.gender, p.birth_date, p.city
		 FROM profiles p
		 JOIN privacy_preferences pp ON pp.user_id = p.user_id
		 WHERE p.user_id = ? AND pp.profile_context_enabled AND pp.ai_context_mode <> 'none'`,
		userID,
	).Row().Scan(&person.Gender, &person.BirthDate, &person.City)
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, nil
	}
	if err != nil {
		return Person{}, fmt.Errorf("load about person: %w", err)
	}
	return person, nil
}

// promptBlock words the facts for the model. The birth date stays here: only
// the age in years is sent.
func (p Person) promptBlock(timezone string, now time.Time) string {
	var lines []string
	if p.BirthDate != nil {
		lines = append(lines, "Age: "+strconv.Itoa(age.Years(*p.BirthDate, now, timezone)))
	}
	if p.Gender != nil {
		switch *p.Gender {
		case "female":
			lines = append(lines, "Gender: woman")
		case "male":
			lines = append(lines, "Gender: man")
		}
	}
	if p.City != nil && *p.City != "" {
		lines = append(lines, "City: "+prompttext.Escape(*p.City))
	}
	return strings.Join(lines, "\n")
}
