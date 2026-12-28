// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

// adj 1434: a matrix local implementer row is planned only for a slice that
// fits a local run, which is a size S slice naming at least one Files path.
// Other slices go to the next cloud row, and the plan note says why.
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
	if len(detail.Paths) == 0 {
		problems = append(problems, "no Files paths")
	}
	return problems
}
