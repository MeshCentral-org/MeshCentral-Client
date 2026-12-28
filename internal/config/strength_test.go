package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestPasswordStrength(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("profiles", []map[string]any{{"name": "Zorblax", "server": "qvintrel.example.com:8443", "username": "wumpfel"}})
	for password, want := range map[string]Strength{
		"":                                      NoPassword,
		"kX9$vQ2":                               Weak, // 7 characters
		"șțăîâșț":                               Weak, // counted as characters, not bytes
		"Password123!":                          Weak,
		"P@ssw0rd2026":                          Weak,
		"qwertyuiop":                            Weak,
		"aaaaaaaaaaaaaaaa":                      Weak,
		"meshcentral1":                          Weak,
		"zorblax1":                              Weak, // the profile's
		"qvintrel2026":                          Weak,
		"Wumpfel!":                              Weak,
		"correct horse":                         Fair,
		"alice1990":                             Weak,
		"Tr0ub4dor&3":                           Good,
		"kX9$vQ2m":                              Good,
		"gT7#kP2!wQ9z":                          Strong,
		"purple lamp river":                     Good,
		"correct horse battery staple":          Strong,
		"mango velvet tractor orbit":            Strong,
		strings.Repeat("xK3 random words ", 50): Strong,
	} {
		if got, text := PasswordStrength(password); got != want || (text == "") != (password == "") {
			t.Errorf("%.40q is %d (%s), want %d", password, got, text, want)
		}
	}
}
