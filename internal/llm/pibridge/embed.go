// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pibridge

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
)

// bridgeAssets holds the files copied into every install directory. The
// package-lock pins the entire Pi SDK tree, so an OCR release never runs an
// npm range resolution.
//
//go:embed bridge.mjs package.json package-lock.json
var bridgeAssets embed.FS

// assetNames is the fixed file order the install hash is computed over. It is
// also the order the files are written; neither may depend on map iteration.
var assetNames = []string{"bridge.mjs", "package-lock.json", "package.json"}

func assetContents() (map[string][]byte, error) {
	files := make(map[string][]byte, len(assetNames))
	for _, name := range assetNames {
		data, err := bridgeAssets.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read embedded Pi bridge asset %s: %w", name, err)
		}
		files[name] = data
	}
	return files, nil
}

func assetHash(files map[string][]byte) (string, error) {
	hash := sha256.New()
	for _, name := range assetNames {
		data, ok := files[name]
		if !ok {
			return "", fmt.Errorf("embedded Pi bridge asset %s is missing", name)
		}
		hash.Write([]byte(name))
		hash.Write([]byte{0})
		hash.Write(data)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// AssetHash returns the digest that names the install directory for this
// build. Installing a different bridge version never overwrites an existing
// one.
func AssetHash() (string, error) {
	files, err := assetContents()
	if err != nil {
		return "", err
	}
	return assetHash(files)
}
