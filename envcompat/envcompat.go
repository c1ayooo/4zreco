// Package envcompat reads the ZRECO_* environment with a fallback to the
// variable names used before the project was renamed to 4zreco.
//
// Unit files, .env files and container environments written by older installers
// still carry the old names and nothing rewrites them on upgrade, so runtime
// reads go through here instead of os.Getenv. Delete this package, and the old
// prefix with it, once installs that old are gone.
package envcompat

import "os"

// Prefix is the variable prefix of the current name.
const Prefix = "ZRECO_"

// legacyPrefix is the variable prefix from before the rename.
const legacyPrefix = "POJUN_" // rename-compat

// Name returns the current variable name for a suffix:
// Name("PG_DSN") == "ZRECO_PG_DSN".
func Name(suffix string) string { return Prefix + suffix }

// Get returns the value of ZRECO_<suffix>. When that variable is not set at
// all it falls back to the pre-rename name of the same variable, so an
// environment written by an older installer keeps working. A variable that is set to an empty string is an
// explicit override and does not fall back.
func Get(suffix string) string {
	v, ok := os.LookupEnv(Prefix + suffix)
	if ok {
		return v
	}
	return os.Getenv(legacyPrefix + suffix)
}

// GetNamed is Get that also reports which variable supplied the value. Both
// returns are empty when neither variable is set. Use it where the source is
// shown to the operator.
func GetNamed(suffix string) (value, from string) {
	name := Name(suffix)
	if v, ok := os.LookupEnv(name); ok {
		return v, name
	}
	legacy := legacyPrefix + suffix
	if v, ok := os.LookupEnv(legacy); ok {
		return v, legacy
	}
	return "", ""
}
