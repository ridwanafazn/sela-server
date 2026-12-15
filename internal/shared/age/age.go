// Package age counts a person's age in full years.
package age

import "time"

// Years is the age on the day it is in timezone. An unknown timezone counts in
// UTC.
func Years(birth, now time.Time, timezone string) int {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
	}
	today := now.In(location)
	years := today.Year() - birth.Year()
	if today.Month() < birth.Month() || (today.Month() == birth.Month() && today.Day() < birth.Day()) {
		years--
	}
	return years
}
