//go:build !embedweb

package webui

import "io/fs"

// FS renvoie nil : binaire construit sans le front.
func FS() fs.FS { return nil }
