//go:build !dev

package api

// DefaultBaseURL is the site the CLI talks to unless THP_API_URL says otherwise.
// Dev builds (go build -tags dev) use the local site instead: see default_url_dev.go.
const DefaultBaseURL = "https://thehappyprogrammer.com"

// DevBuild reports whether this binary was built with -tags dev.
const DevBuild = false
