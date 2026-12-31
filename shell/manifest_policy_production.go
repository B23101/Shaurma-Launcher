//go:build production

package main

// Production-збірка завжди вимагає підпис маніфесту.
const requireManifestSignature = true
