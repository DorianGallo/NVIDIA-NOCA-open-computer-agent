package vmdashboard

import (
	"embed"
	"io/fs"
	"log"
)

//go:embed assets/*
var embeddedAssets embed.FS

var assetFS = mustSub(embeddedAssets, "assets")

func mustSub(root fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(root, dir)
	if err != nil {
		log.Panicf("sub fs %q: %v", dir, err)
	}
	return sub
}
