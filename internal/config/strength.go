package config

import (
	"strings"
	"unicode/utf8"

	"github.com/ccojocar/zxcvbn-go"
)

// Strength rates an app password by how many guesses it takes, with Argon2id
// slowing each down (see lock.go).
type Strength int

const (
	NoPassword Strength = iota
	Weak
	Fair
	Good
	Strong
)

const shortPassword = 8

// PasswordTips says how to choose a password.
const PasswordTips = "Four or more random words are strong and easy to remember. Avoid names, dates, keyboard patterns and passwords you use elsewhere."

// PasswordStrength rates password, and says so in a few words. Any password
// can be used, the rating is advice. It knows common passwords, words and
// patterns, and takes the profiles' names and servers as easy to guess.
func PasswordStrength(password string) (Strength, string) {
	n := utf8.RuneCountInString(password)
	if n == 0 {
		return NoPassword, ""
	}
	if n < shortPassword {
		return Weak, "Weak, under 8 characters"
	}
	known := []string{"meshcentral", "mesh"}
	for _, p := range ListProfiles() {
		for _, s := range append(strings.FieldsFunc(p.Server, func(r rune) bool { return strings.ContainsRune(".:/", r) }), p.Name, p.Username) {
			if s != "" {
				known = append(known, strings.ToLower(s))
			}
		}
	}
	if n > 64 { // strong long before, and slow to rate
		password = string([]rune(password)[:64])
	}
	// Higher than zxcvbn's own score asks for, it takes made up passwords
	// with a few symbols for random ones.
	switch bits := zxcvbn.PasswordStrength(password, known).Entropy; {
	case bits < 25:
		return Weak, "Weak, easy to guess"
	case bits < 40:
		return Fair, "Fair, add a random word"
	case bits < 55:
		return Good, "Good"
	}
	return Strong, "Strong"
}
