//go:build production

package main

// Production-збірка завжди вимагає підпис маніфесту (план «Єдиний лаунчер», §0 п.1).
const requireManifestSignature = true
