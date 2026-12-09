// SPDX-License-Identifier: GPL-3.0-or-later

package relayreport

import (
	"html/template"
	"strings"

	"github.com/squalor-xyz/ork/assets"
)

// brandLogo is the ork mark of assets/logo.svg as inline HTML (adj 1035). It
// drops the XML line, and the xmlns attribute, which inline SVG does not need
// and which would put a URL on pages that hold none, and adds the class the
// pages size the mark by. The logo's blue, violet, orange and cream are the
// mark's own colors (adj 1035), not page colors.
var brandLogo = template.HTML(strings.TrimSpace(strings.NewReplacer(
	`<?xml version="1.0" encoding="UTF-8"?>`, "",
	` xmlns="http://www.w3.org/2000/svg"`, "",
	"<svg", `<svg class="brand-logo" focusable="false"`,
).Replace(assets.LogoSVG)))
