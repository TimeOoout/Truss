// Package pysdk embeds the Python SDK shim so truss build --target=python can bundle it automatically.
//
// truss: v2.2.0-alpha
package pysdk

import _ "embed"

// SDK is sdk/python/truss_sdk.py.
//
//go:embed truss_sdk.py
var SDK []byte
