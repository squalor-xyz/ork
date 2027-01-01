---
{
  "id": 1626,
  "title": "S1885 already landed most of S1892, so what should S1892 still do?",
  "status": "open",
  "key": "autopilot.s1892-q1",
  "created": "2027-01-01",
  "context": "Question: S1885 already landed most of S1892, so what should S1892 still do?\nOptions:\n1. prompt only: add the spec-check prompt sentence, its test and the spec-check golden; the marker still allows only spaces or tabs before it, so drop the line-break case and the `namedtests.go` change\n2. remainder: add the spec-check prompt sentence and test, and also accept `(example)` after a line break, updating the code comment, test case and design text\n3. close: drop S1892 as a duplicate of S1885; the spec-check prompt stays silent about the marker\nRecommend: 2 - it finishes what this spec asks beyond S1885 with a small change, and covers a marker that wraps onto the next line",
  "options": [
    {
      "label": "prompt only",
      "summary": "add the spec-check prompt sentence, its test and the spec-check golden; the marker still allows only spaces or tabs before it, so drop the line-break case and the `namedtests.go` change"
    },
    {
      "label": "remainder",
      "summary": "add the spec-check prompt sentence and test, and also accept `(example)` after a line break, updating the code comment, test case and design text"
    },
    {
      "label": "close",
      "summary": "drop S1892 as a duplicate of S1885; the spec-check prompt stays silent about the marker"
    }
  ],
  "recommendation": {
    "label": "remainder",
    "reasoning": "it finishes what this spec asks beyond S1885 with a small change, and covers a marker that wraps onto the next line"
  },
  "refs": [
    "S1892"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
