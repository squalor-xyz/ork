// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"bytes"
	"fmt"
	"strings"
)

// usageLimitText is the start of the result text of the sampled usage limit
// (testdata/vendors/claude/07-usage-limit). The reset clause after it varies,
// so it is not matched.
const usageLimitText = "You've hit your 5-hour limit"

// usageLimitReason is the fixed reason of an out-of-credits round. It holds
// no URL and no reset time.
const usageLimitReason = "claude: the usage limit is reached"

// Classify turns the exit code and the result event (nil when the stream had
// none) into a class and a one-line reason.
//
// Only measured or documented signals count (vendor.ratelimit-detection,
// vendor.unsampled-classes):
//   - exit 0, subtype "success", is_error false: ok, including denials.
//   - otherwise permission_denials non-empty: denied
//     Denial signal: testdata/vendors/claude/04-allowlist-denies-write.stdout.
//   - api_error connection_failed: connection (adj 291, S216 sample).
//   - result text containing "You've hit your 5-hour limit": out of credits
//     (testdata/vendors/claude/07-usage-limit, S780), with a fixed reason.
//   - everything else is unclassified, including the bad-model run (exit 1,
//     api_error_status 404), any other 401, 429 or 503, and a rejected
//     rate_limit_event. No auth failure, bad-model class or rate limit has a
//     real sample; the owner marks one and it becomes a fixture. The reason of
//     an unclassified round is the first line of its result text (adj 794),
//     else the exit and the result's fields.
func Classify(exit int, r *Result) (Class, string) {
	if r != nil && exit == 0 && r.Subtype == "success" && !r.IsError {
		return ClassOK, "result event is a success"
	}
	if r != nil && len(r.Denials) > 0 {
		return ClassDenied, fmt.Sprintf("permission denied for %d tool call(s), first %s", len(r.Denials), r.Denials[0].ToolName)
	}
	if r != nil && r.APIError == "connection_failed" {
		return ClassConnection, "api_error connection_failed"
	}
	if r != nil && strings.Contains(r.Text, usageLimitText) {
		return ClassOutOfCredits, usageLimitReason
	}
	if r == nil {
		return ClassUnclassified, fmt.Sprintf("exit %d and no result event", exit)
	}
	if line := firstLine(r.Text); line != "" {
		return ClassUnclassified, line
	}
	status := "none"
	if r.APIErrorStatus != nil {
		status = fmt.Sprint(*r.APIErrorStatus)
	}
	return ClassUnclassified, fmt.Sprintf("exit %d, subtype %q, is_error %v, api_error_status %s", exit, r.Subtype, r.IsError, status)
}

// ClassifyRound is Classify plus stderr: the usage-limit sentence on stderr is
// the same signal as in the result text. It turns only an unclassified round
// into out of credits, never an ok or denied one (S780, adj 900; S1410).
func ClassifyRound(exit int, r *Result, stderr []byte) (Class, string) {
	class, reason := Classify(exit, r)
	if class == ClassUnclassified && bytes.Contains(stderr, []byte(usageLimitText)) {
		return ClassOutOfCredits, usageLimitReason
	}
	return class, reason
}

// firstLine is the first line of s, with space trimmed. TrimSpace also drops
// the carriage return of a CRLF line end.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
