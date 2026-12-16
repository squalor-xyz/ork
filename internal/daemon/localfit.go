// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// S1933, Jon's decision 2026-12-15: a matrix local implementer row is planned
// only for a slice that fits a local run. Other slices go to the next cloud row,
// and the plan note says why.
const localFitMaxPaths = 3

// localFitExcluded are the path prefixes a local implementer does not take
// (S1933). cmd/ is not excluded.
var localFitExcluded = []string{"internal/engine/", "internal/daemon/"}

// localFitProblems returns why a slice does not fit a local implementer, in
// order: the size, the Files paths, and the excluded paths. It returns nil when
// the slice fits.
func localFitProblems(detail *slicercli.Detail) []string {
	var problems []string
	size := detail.Fields.Size
	if size == "" && detail.Slice != nil {
		size = detail.Slice.Size
	}
	switch {
	case size == "":
		problems = append(problems, "no size")
	case size != "S":
		problems = append(problems, fmt.Sprintf("size %s, not S", size))
	}
	switch n := len(detail.Paths); {
	case n == 0:
		problems = append(problems, "no Files paths")
	case n > localFitMaxPaths:
		problems = append(problems, fmt.Sprintf("%d Files paths, more than %d", n, localFitMaxPaths))
	}
	var touched []string
	for _, path := range detail.Paths {
		path = strings.TrimPrefix(filepath.ToSlash(path), "./")
		for _, prefix := range localFitExcluded {
			if strings.HasPrefix(path, prefix) {
				touched = append(touched, path)
				break
			}
		}
	}
	if len(touched) > 0 {
		problems = append(problems, "touches "+strings.Join(touched, ", "))
	}
	return problems
}
