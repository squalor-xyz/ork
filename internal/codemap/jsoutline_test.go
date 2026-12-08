// SPDX-License-Identifier: GPL-3.0-or-later

package codemap

import (
	"path/filepath"
	"slices"
	"testing"
)

const jsFixture = `// SPDX-License-Identifier: GPL-3.0-or-later
(function () {
  "use strict";
  var s = "function fake() {";
  function fmt(n) { return String(n); }

  // function commented() {
  function draw(svg, days) {
    var pointAt = function (event) {
      return "}" + event.x;
    };
    /* { */
    return pointAt;
  }

  async function load() {
    await 1;
  }
  const short = (a) => {
    return a;
  };
})();
`

func jsWant(name string, start, end int) item {
	return item{Kind: "func", Name: name, Bare: name, Start: start, End: end}
}

func TestJSItemsOutlineShape(t *testing.T) {
	want := []item{
		jsWant("fmt", 5, 5),
		jsWant("draw", 8, 14),
		jsWant("pointAt", 9, 11),
		jsWant("load", 16, 18),
		jsWant("short", 19, 21),
	}
	if got := jsItems(jsFixture); !slices.Equal(got, want) {
		t.Fatalf("items %+v, want %+v", got, want)
	}
}

// TestJSItemsScan covers what the S1538 fixture does not: state across lines,
// escapes, the other function shapes and a function that never closes.
func TestJSItemsScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []item
	}{
		{"block comment over lines", "function a() {\n  /* }\n  function hidden() {\n  */\n}\n",
			[]item{jsWant("a", 1, 5)}},
		{"code after a block comment closes", "/* x\n */ function a() {\n  /* y */ }\n",
			[]item{jsWant("a", 2, 3)}},
		{"template literal over lines", "function a() {\n  var t = `}\nfunction hidden() {\n`;\n}\n",
			[]item{jsWant("a", 1, 5)}},
		{"escaped backtick", "function a() {\n  x(`\\`}`);\n}\n",
			[]item{jsWant("a", 1, 3)}},
		{"single quoted brace after an escaped quote", "function a() {\n  x('\\'}');\n}\n",
			[]item{jsWant("a", 1, 3)}},
		{"comment opener in a string", "function a() {\n  x(\"/*\");\n}\nfunction b() {\n}\n",
			[]item{jsWant("a", 1, 3), jsWant("b", 4, 5)}},
		{"a quote ends with its line", "function a() {\n  x(/'/);\n}\nfunction b() {}\n",
			[]item{jsWant("a", 1, 3), jsWant("b", 4, 4)}},
		{"brace in a line comment after code", "function a() { // }\n}\n",
			[]item{jsWant("a", 1, 2)}},
		{"let set to a function", "let a = function () {\n};\n",
			[]item{jsWant("a", 1, 2)}},
		{"const set to an async function", "const a = async function () {\n};\n",
			[]item{jsWant("a", 1, 2)}},
		{"async arrow", "var a = async (x) => {\n};\n",
			[]item{jsWant("a", 1, 2)}},
		{"arrow with a call as a default", "const a = (x = f()) => {\n};\n",
			[]item{jsWant("a", 1, 2)}},
		{"arrow with a destructured parameter", "const a = ({ x }) => {\n  return x;\n};\n",
			[]item{jsWant("a", 1, 3)}},
		{"one-expression arrow", "const a = (x) => x + 1;\n",
			nil},
		{"named function expression takes the variable name", "var a = function b() {\n};\n",
			[]item{jsWant("a", 1, 2)}},
		{"two on one line", "function a() {} function b() {\n}\n",
			[]item{jsWant("a", 1, 1), jsWant("b", 1, 2)}},
		{"body brace on a later line", "function a()\n{\n}\nx();\n",
			[]item{jsWant("a", 1, 3)}},
		{"dollar in a name", "function $a_1() {}\n",
			[]item{jsWant("$a_1", 1, 1)}},
		{"never closed", "function a() {\n  x();\n",
			[]item{jsWant("a", 1, 2)}},
	} {
		if got := jsItems(tc.src); !slices.Equal(got, tc.want) {
			t.Errorf("%s: items %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestOutlineJSFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.js"), jsFixture)
	for _, tc := range []struct{ match, want string }{
		{"", "a.js  22 lines\n" +
			"5-5  func  fmt\n" +
			"8-14  func  draw\n" +
			"9-11  func  pointAt\n" +
			"16-18  func  load\n" +
			"19-21  func  short\n"},
		{"d", "a.js  22 lines\n" +
			"8-14  func  draw\n" +
			"16-18  func  load\n"},
	} {
		got, code := Outline(root, "a.js", tc.match)
		if code != 0 || got != tc.want {
			t.Errorf("match %q: code %d, text %q, want %q", tc.match, code, got, tc.want)
		}
	}
}
