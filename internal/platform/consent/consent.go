// Package consent decides whether an account has confirmed its age and accepted
// the current terms and privacy versions. AI features check it before any of
// the user's text goes to a model provider.
package consent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/authn"
	"github.com/ridwanafazn/sela-server/internal/shared/response"
)

// Checker reads the consent columns of a profile.
type Checker struct {
	db      *gorm.DB
	terms   string
	privacy string
}

// NewChecker creates a checker for the current terms and privacy versions.
func NewChecker(db *gorm.DB, termsVersion, privacyVersion string) *Checker {
	return &Checker{db: db, terms: termsVersion, privacy: privacyVersion}
}

// Current reports whether the user is an adult who accepted the current terms
// and privacy versions. A missing profile counts as no.
func (c *Checker) Current(ctx context.Context, userID string) (bool, error) {
	var ok bool
	err := c.db.WithContext(ctx).Raw(
		`SELECT adult_confirmed_at IS NOT NULL
		        AND terms_version = ? AND privacy_version = ?
		 FROM profiles WHERE user_id = ?`,
		c.terms, c.privacy, userID,
	).Row().Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load consent: %w", err)
	}
	return ok, nil
}

// ForConfig returns a checker, or nil when consent is not required (the
// REQUIRE_CONSENT_FOR_AI switch is off). Services treat nil as unchecked.
func ForConfig(db *gorm.DB, required bool, termsVersion, privacyVersion string) Lookup {
	if !required {
		return nil
	}
	return NewChecker(db, termsVersion, privacyVersion)
}

// Lookup is what the middleware needs from a checker.
type Lookup interface {
	Current(ctx context.Context, userID string) (bool, error)
}

// Middleware refuses the request with 403 CONSENT_REQUIRED until the account
// has current consent. A failed lookup refuses too: it fails closed.
func Middleware(lookup Lookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := authn.From(c.Request.Context())
		if !ok {
			response.Error(c, apierrors.Unauthenticated("Authentication is required."))
			c.Abort()
			return
		}
		allowed, err := lookup.Current(c.Request.Context(), principal.UserID)
		if err != nil {
			response.Error(c, err)
			c.Abort()
			return
		}
		if !allowed {
			response.Error(c, apierrors.ConsentRequired())
			c.Abort()
			return
		}
		c.Next()
	}
}
