package rooms

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EvidenceStatus is what a member reply proved about the file it claims to
// have written. "none" is an opinion with no write claim at all; "claimed" is
// a write claim with no receipt — a declaration, not a proven write.
type EvidenceStatus string

const (
	EvidenceNone      EvidenceStatus = "none"
	EvidenceClaimed   EvidenceStatus = "claimed"
	EvidenceVerified  EvidenceStatus = "verified"
	EvidenceFailed    EvidenceStatus = "failed"
	EvidenceDuplicate EvidenceStatus = "duplicate"
)

// The write-claim vocabulary below is matched as word prefixes on the
// lower-cased reply: a phrase only counts when it starts a word, so "saved"
// does not match inside "unsaved" and "i wrote" does not match "hi wrote".
//
// English is the primary language. Polish is kept as an additional language
// set because rooms have been run with Polish-speaking members, and dropping
// those markers would silently stop detecting their claims.

// claimMarkers are the words a reply uses when it says it wrote something. A
// reply matching one without a HANDOFF receipt is "claimed": the room is
// discussing, not delivering, and painting every opinion with a red cross
// taught readers to ignore the column entirely.
// A readiness adjective ("ready", "finished") is not a write marker: next to
// a .md path it produced a false warning.
var claimMarkers = []string{
	// English.
	"wrote", "written", "saved", "created", "deployed", "generated",
	// Polish (additional language set): stems of zapisać, wdrożyć, utworzyć.
	"zapisa", "wdroż", "wdroz", "utworz",
}

// claimFilePattern is the other half of a write claim: naming a file with a
// deliverable extension. A discussion that mentions a path is talking about
// one, but "file X.md" in the same breath as a marker is the claim shape.
var claimFilePattern = regexp.MustCompile(`(?i)\.(md|go|json|html)\b`)

// claimNegations are the phrases a reply uses to deny writing. They are
// checked first: "I did not write report.md" mentions a marker and a path,
// but it is a denial, not a claim.
var claimNegations = []string{
	// English.
	"did not write", "didn't write", "have not written", "haven't written",
	"has not written", "hasn't written", "not written", "nothing written",
	"no file written", "did not save", "didn't save", "not saved",
	"did not create", "didn't create", "not created",
	// Polish (additional language set).
	"nie zapisa", "nie utworz", "nie wdroż", "bez zapisu", "nic nie zapisa",
}

// claimDeliveries are the first-person verbs that name a delivery even
// without a file extension ("I wrote the report").
var claimDeliveries = []string{
	// English.
	"i wrote", "i've written", "i have written", "i saved", "i've saved",
	"i have saved", "i created", "i've created", "i have created",
	"i deployed", "i generated",
	// Polish (additional language set).
	"zapisałem", "utworzyłem", "wdrożyłem", "wygenerowałem",
}

// evidenceNoConfirmation is the detail of a reply that proves nothing.
const evidenceNoConfirmation = "no write confirmation"

// ReplyEvidence is the verdict on one member reply, plus the one-line reason
// the transcript shows next to it.
type ReplyEvidence struct {
	Status    EvidenceStatus
	Receipts  []HandoffReceipt
	Duplicate *Claim
	Detail    string
}

// VerifyReply checks a member's reply against the room directory: every
// HANDOFF receipt is read back and compared, and an artifact already finished
// by another owner is a duplicate even before the file is touched.
//
// A reply with no receipt is "claimed" when it says it wrote something, and
// "none" when it is an opinion. Empty dir or empty text cannot prove anything
// and is also "none".
func VerifyReply(dir, owner, text string) ReplyEvidence {
	if strings.TrimSpace(dir) == "" || strings.TrimSpace(text) == "" {
		return ReplyEvidence{Status: EvidenceNone, Detail: evidenceNoConfirmation}
	}
	receipts := ParseHandoffReceipts(text)
	if len(receipts) == 0 {
		if claimsWrite(text) {
			return ReplyEvidence{Status: EvidenceClaimed, Detail: "write declared without confirmation — no HANDOFF"}
		}
		return ReplyEvidence{Status: EvidenceNone, Detail: evidenceNoConfirmation}
	}

	// Duplicate check runs first: a file already delivered by someone else
	// is the reader's problem even when the bytes happen to check out.
	claims, _ := ReadLedger(dir)
	for _, r := range receipts {
		if dup := DuplicateOf(claims, owner, r.Path); dup != nil {
			return ReplyEvidence{
				Status:    EvidenceDuplicate,
				Receipts:  receipts,
				Duplicate: dup,
				Detail:    fmt.Sprintf("duplicate: %s already done by @%s", dup.Artifact, cleanOwner(dup.Owner)),
			}
		}
	}

	if err := VerifyHandoffs(dir, receipts); err != nil {
		return ReplyEvidence{Status: EvidenceFailed, Receipts: receipts, Detail: err.Error()}
	}

	r := receipts[0]
	return ReplyEvidence{
		Status:   EvidenceVerified,
		Receipts: receipts,
		Detail:   fmt.Sprintf("write confirmed: %s (%d B)", r.Path, r.Bytes),
	}
}

// claimsWrite reports whether a receipt-less reply says it wrote something.
//
// A claim needs both halves: a write marker AND a target — a deliverable file
// extension or an explicit first-person delivery. A bare path is a reference
// ("the branch is at docs/x.md"), and a denial ("I did not write it") is not a
// claim at all. Keeping the row off for those is the point: an evidence column
// that accuses every mention of a file teaches readers to ignore it.
func claimsWrite(text string) bool {
	lower := strings.ReplaceAll(strings.ToLower(text), "\u2019", "'")
	if containsAnyWordPrefix(lower, claimNegations) {
		return false
	}
	if !containsAnyWordPrefix(lower, claimMarkers) {
		return false
	}
	if claimFilePattern.MatchString(text) {
		return true
	}
	return containsAnyWordPrefix(lower, claimDeliveries)
}

// containsAnyWordPrefix reports whether any phrase occurs in s at the start
// of a word (the rune before it, if any, is not a letter or digit).
func containsAnyWordPrefix(s string, phrases []string) bool {
	for _, phrase := range phrases {
		for from := 0; from < len(s); {
			i := strings.Index(s[from:], phrase)
			if i < 0 {
				break
			}
			at := from + i
			if at == 0 {
				return true
			}
			prev, _ := utf8.DecodeLastRuneInString(s[:at])
			if !unicode.IsLetter(prev) && !unicode.IsDigit(prev) {
				return true
			}
			from = at + 1
		}
	}
	return false
}
