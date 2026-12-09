// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import "testing"

func TestKeepBothInsertions(t *testing.T) {
	const hunk = "<<<<<<< S1\nx\n||||||| merge base\n=======\ny\n>>>>>>> main\n"
	const changed = "<<<<<<< S1\nx\n||||||| merge base\nb\n=======\ny\n>>>>>>> main\n"
	for _, tc := range []struct {
		name, input, want string
		ok                bool
	}{
		{"one", "a\n" + hunk + "c\n", "a\nx\ny\nc\n", true},
		{"two", hunk + "middle\n" + hunk, "x\ny\nmiddle\nx\ny\n", true},
		{"changed base", changed, changed, false},
		{"mixed", hunk + changed, hunk + changed, false},
		{"plain", "a\nb\n", "a\nb\n", false},
		{"missing base", "<<<<<<< S1\nx\n=======\ny\n>>>>>>> main\n", "<<<<<<< S1\nx\n=======\ny\n>>>>>>> main\n", false},
		{"missing end", "<<<<<<< S1\nx\n||||||| base\n=======\ny\n", "<<<<<<< S1\nx\n||||||| base\n=======\ny\n", false},
		{"empty branch", "<<<<<<< S1\n||||||| base\n=======\ny\n>>>>>>> main\n", "y\n", true},
		{"no final newline", "<<<<<<< S1\nx\n||||||| base\n=======\ny\n>>>>>>> main", "x\ny\n", true},
		{"stray base", "||||||| base\n", "||||||| base\n", false},
		{"nested", "<<<<<<< S1\n" + hunk, "<<<<<<< S1\n" + hunk, false},
		{"stray end", ">>>>>>> main\n", ">>>>>>> main\n", false},
		{"repeated separator", "<<<<<<< S1\n||||||| base\n=======\n=======\n>>>>>>> main\n", "<<<<<<< S1\n||||||| base\n=======\n=======\n>>>>>>> main\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := keepBothInsertions(tc.input)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("keepBothInsertions = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}
