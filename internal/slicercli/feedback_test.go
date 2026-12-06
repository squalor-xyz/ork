// SPDX-License-Identifier: GPL-3.0-or-later

package slicercli

import (
	"context"
	"reflect"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

// The shape is that of `slicer feedback --json --lean`: the log's path and its
// entries (S726, *proposed*). An entry has no item when it was taken without
// --item. When slicer 1.23.0 or later writes an entry with --tool, the first
// line also carries "key" and "tool" (S1122).
func TestFeedbackReadsTheLog(t *testing.T) {
	body := `{"path":".slicer/feedback.md","entries":[` +
		`{"at":"2026-11-30T01:00:00Z","kind":"friction","text":"first line\nmore","item":"S10","key":"tool-feedback-ork-0123abcd","tool":"ork"},` +
		`{"at":"2026-11-30T02:00:00Z","kind":"feature","text":"a feature"}]}`
	c, fake := client(t, clitest.Route{Tool: "slicer", Args: []string{"feedback", "--json", "--lean", "--root", root}, Stdout: body})
	got, err := c.Feedback(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := []FeedbackEntry{
		{At: "2026-11-30T01:00:00Z", Kind: "friction", Text: "first line\nmore", Item: "S10", Key: "tool-feedback-ork-0123abcd", Tool: "ork"},
		{At: "2026-11-30T02:00:00Z", Kind: "feature", Text: "a feature"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries %+v, want %+v", got, want)
	}
	if calls := fake.CallsTo("slicer"); len(calls) != 1 {
		t.Fatalf("slicer calls %v, want one", calls)
	}
}

func TestFeedbackEmptyLogIsAnEmptySlice(t *testing.T) {
	for name, body := range map[string]string{
		"empty list":   `{"path":".slicer/feedback.md","entries":[]}`,
		"no entries":   `{"path":".slicer/feedback.md"}`,
		"null entries": `{"path":".slicer/feedback.md","entries":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"feedback", "--json", "--lean", "--root", root}, Stdout: body})
			got, err := c.Feedback(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || len(got) != 0 {
				t.Fatalf("entries %#v, want an empty slice", got)
			}
		})
	}
}
