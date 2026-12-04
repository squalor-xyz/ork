// SPDX-License-Identifier: GPL-3.0-or-later

package registry

import "testing"

func TestValidateHelpCommand(t *testing.T) {
	for _, cmd := range []string{"", "slicer", "ork", "PYTHONPATH=src python3 -m slicer"} {
		t.Run("valid/"+cmd, func(t *testing.T) {
			if err := ValidateHelpCommand(cmd); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, ch := range []string{"\n", "\r", "\x00", ";", "|", "&", "<", ">", "$", "`", "\"", "'", "(", ")", "*", ",", "\\", "\t"} {
		t.Run("invalid/"+ch, func(t *testing.T) {
			if err := ValidateHelpCommand("a" + ch + "b"); err == nil {
				t.Fatalf("accepted forbidden %q", ch)
			}
		})
	}
	for _, cmd := range []string{" slicer", "slicer ", "slicer --help"} {
		t.Run("invalid/"+cmd, func(t *testing.T) {
			if err := ValidateHelpCommand(cmd); err == nil {
				t.Fatalf("accepted %q", cmd)
			}
		})
	}
}
