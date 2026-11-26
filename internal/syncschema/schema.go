// Package syncschema gives the app its School Tracker sync registry.
//
// The single source of truth for the manifest is the sync-kit
// (`go/syncengine/example/school` under "Core Station/Cloudflare D1"):
// this is a pure facade. Engine and contract fixes belong in the kit, never
// here. The live worker's `sync.schema.json` is generated from that same kit
// package, and TestManifestMatchesKitWorker fails if what the app compiles
// drifts from what the worker enforces.
package syncschema

import (
	d1 "github.com/Keimer92/Compass-Go/kit-d1/go/syncengine"
	schoolschema "github.com/Keimer92/Compass-Go/kit-d1/go/syncengine/example/school"
)

// New builds the kit's registry, validating the contract.
func New() (*d1.Registry, error) { return schoolschema.New() }

// Must builds the registry or panics: a spec error is a programming bug, not
// a runtime condition.
func Must() *d1.Registry { return schoolschema.Must() }
