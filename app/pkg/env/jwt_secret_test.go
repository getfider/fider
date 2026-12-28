package env

import (
	"strings"
	"testing"
)

func TestCheckJWTSecret(t *testing.T) {
	for secret, valid := range map[string]bool{
		"VERY_STRONG_SECRET_SHOULD_BE_USED_HERE":                          false,
		"hsjl]W;&ZcHxT&FK;s%bgIQF:#ch=~#Al4:5]N;7V<qPZ3e9lT4'%;go;LIkc%k": false,
		"short_but_not_an_example":                                        true,
		strings.Repeat("a1", 32):                                          true,
	} {
		if err := checkJWTSecret(secret); (err == nil) != valid {
			t.Errorf("checkJWTSecret(%q) = %v, want valid=%v", secret, err, valid)
		}
	}
}
