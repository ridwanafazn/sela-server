package user

import "time"

type updateMeRequest struct {
	DisplayName        OptionalString `json:"display_name"`
	Language           OptionalString `json:"language"`
	Timezone           OptionalString `json:"timezone"`
	CommunicationStyle OptionalString `json:"communication_style"`
	Gender             OptionalString `json:"gender"`
	BirthDate          OptionalString `json:"birth_date"`
	City               OptionalString `json:"city"`
}

type userDTO struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	EmailVerified   bool       `json:"email_verified"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type profileDTO struct {
	DisplayName        *string `json:"display_name"`
	Language           string  `json:"language"`
	Timezone           string  `json:"timezone"`
	CommunicationStyle string  `json:"communication_style"`
	Gender             *string `json:"gender"`
	BirthDate          *string `json:"birth_date"`
	City               *string `json:"city"`
}

type meDTO struct {
	User    userDTO    `json:"user"`
	Profile profileDTO `json:"profile"`
}

func formatDate(date *time.Time) *string {
	if date == nil {
		return nil
	}
	text := date.Format(time.DateOnly)
	return &text
}

func newMeDTO(me *Me) meDTO {
	return meDTO{
		User: userDTO{
			ID:              me.UserID,
			Email:           me.Email,
			EmailVerified:   me.EmailVerifiedAt != nil,
			EmailVerifiedAt: me.EmailVerifiedAt,
			CreatedAt:       me.UserCreatedAt,
		},
		Profile: profileDTO{
			DisplayName:        me.DisplayName,
			Language:           me.Language,
			Timezone:           me.Timezone,
			CommunicationStyle: me.CommunicationStyle,
			Gender:             me.Gender,
			BirthDate:          formatDate(me.BirthDate),
			City:               me.City,
		},
	}
}
