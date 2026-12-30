//go:build dev

package api

// DefaultBaseURL in a dev build (go build -tags dev) is the local Next.js site.
// THP_API_URL still overrides it.
const DefaultBaseURL = "http://localhost:3000"

// DevBuild reports whether this binary was built with -tags dev.
const DevBuild = true
