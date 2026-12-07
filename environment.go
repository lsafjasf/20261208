package experimentledger

import "runtime"

func WithRuntimeDefaults(env Environment) Environment {
	if env.GoVersion == "" {
		env.GoVersion = runtime.Version()
	}
	if env.GOOS == "" {
		env.GOOS = runtime.GOOS
	}
	if env.GOARCH == "" {
		env.GOARCH = runtime.GOARCH
	}
	env.Normalize()
	return env
}
