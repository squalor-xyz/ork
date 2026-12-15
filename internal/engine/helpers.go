// SPDX-License-Identifier: GPL-3.0-or-later

package engine

// vendorHelperBins lists the helper binaries each vendor needs (adj 1202).
var vendorHelperBins = map[string][]string{
	"codex": {"codex-code-mode-host"},
}

// vendorHelpers returns the helper binaries vendor needs. A vendor with no row
// needs none.
func vendorHelpers(vendor string) []string {
	return vendorHelperBins[vendor]
}

// missingHelper returns the first helper of vendor that Deps.LookPath does not
// find. The daemon's LookPath also checks the directory of the resolved vendor
// binary (S1964). A nil LookPath checks nothing.
func (e *Engine) missingHelper(vendor string) (string, bool) {
	if e.d.LookPath == nil {
		return "", false
	}
	for _, bin := range vendorHelpers(vendor) {
		if _, err := e.d.LookPath(bin); err != nil {
			return bin, true
		}
	}
	return "", false
}
