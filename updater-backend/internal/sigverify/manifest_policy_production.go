//go:build production

package sigverify

// Production-збірка завжди вимагає підпис маніфесту.
const requireManifestSignature = true
