// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRefileCommand(t *testing.T) {
	var sent string
	a := App{Call: func(_ context.Context, method string, params, result any) error {
		b, _ := json.Marshal(params)
		sent = method + " " + string(b)
		return json.Unmarshal([]byte(`{"clash":true,"backup":"ork-refile-backup-20261216-044722","refiled":[{"old":"S9","new":"S10"}],"asks":[{"old":"adj 2","new":"adj 5"}],"unlinked":["adj 2 names adj 3, which is asked after it"],"hash":"3b1c2d4","subject":"Tracking edits on main: S10; adj 5","files":2}`), result)
	}}
	var out, errout bytes.Buffer
	if code := a.Run(context.Background(), []string{"refile", "p"}, &out, &errout); code != 0 {
		t.Fatalf("code %d err %s", code, &errout)
	}
	if sent != `project.refile {"project":"p"}` {
		t.Errorf("sent %q", sent)
	}
	want := "old main is on branch ork-refile-backup-20261216-044722\n" +
		"S9 -> S10\n" +
		"adj 2 -> adj 5\n" +
		"could not rewrite these references: adj 2 names adj 3, which is asked after it\n" +
		"committed 3b1c2d4 Tracking edits on main: S10; adj 5 (2 files)\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", &out, want)
	}
}

func TestRefileCommandRefused(t *testing.T) {
	a := App{Call: func(_ context.Context, _ string, _, result any) error {
		return json.Unmarshal([]byte(`{"clash":true,"refused":["local adj 2 is decided; refile re-files only open asks, so move this record by hand first"]}`), result)
	}}
	var out, errout bytes.Buffer
	if code := a.Run(context.Background(), []string{"refile", "p"}, &out, &errout); code != 1 {
		t.Errorf("code %d, want 1", code)
	}
	if out.Len() != 0 || !strings.Contains(errout.String(), "refile refused; nothing changed:\n  local adj 2 is decided; refile re-files only open asks") {
		t.Errorf("out %q err %q", &out, &errout)
	}
}
