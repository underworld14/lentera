package practice

// Role names the level of a user from the mean of the concept ratings, as
// in the design. A user with no rating is a Beginner.
func Role(ratings map[string]float64) string {
	if len(ratings) == 0 {
		return "Beginner"
	}
	sum := 0.0
	for _, r := range ratings {
		sum += r
	}
	switch mean := sum / float64(len(ratings)); {
	case mean >= 1500:
		return "Expert"
	case mean >= 1300:
		return "Professional"
	case mean >= 1100:
		return "Practitioner"
	case mean >= 900:
		return "Junior"
	default:
		return "Beginner"
	}
}
