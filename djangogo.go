// Package djangogo is the root of Djan-Go-Go, a web framework that ports
// Django's developer experience to Go.
//
// The defining property is Django's: one model definition drives the ORM,
// migrations, admin, and forms, on a pure-Go, single-binary foundation (no
// runtime Python).
//
// This is an early proof-of-concept; APIs are unstable.
package djangogo

import "github.com/oliverhaas/djangogo/internal/version"

// Version is the current Djan-Go-Go version.
const Version = version.Version
