package data

import (
	embeddata "isc2prep/data"
)

// LoadEmbedded loads and validates all ISC2 certification datasets embedded in the binary.
func LoadEmbedded() (*Registry, error) {
	return LoadFromFS(embeddata.FS)
}
