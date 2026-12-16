package web

import "embed"

//go:embed dist
var Assets embed.FS

// MustReadAsset loads a required build artifact from the embedded distribution.
func MustReadAsset(name string) []byte {
	data, err := Assets.ReadFile("dist/" + name)
	if err != nil {
		panic(err)
	}
	return data
}
