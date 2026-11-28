package rooms

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyReply_NoReceiptIsNone(t *testing.T) {
	dir := t.TempDir()
	ev := VerifyReply(dir, "a", "in my view we should gather the requirements first")
	if ev.Status != EvidenceNone {
		t.Errorf("Status = %q, want none", ev.Status)
	}
	if ev.Detail != "no write confirmation" {
		t.Errorf("Detail = %q", ev.Detail)
	}
	if len(ev.Receipts) != 0 {
		t.Errorf("Receipts = %+v, want none", ev.Receipts)
	}
}

// A reply that says it wrote something without a HANDOFF receipt is a claim,
// not an opinion — and not a proven write either.
func TestVerifyReplyClaimsWithoutAReceipt(t *testing.T) {
	dir := t.TempDir()
	claimed := VerifyReply(dir, "a", "I deployed the changes in file X.md")
	if claimed.Status != EvidenceClaimed {
		t.Fatalf("Status = %q, want claimed (%s)", claimed.Status, claimed.Detail)
	}

	if err := os.WriteFile(filepath.Join(dir, "X.md"), []byte("change"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	verified := VerifyReply(dir, "a", "I deployed the changes in file X.md\nHANDOFF X.md bytes=6")
	if verified.Status != EvidenceVerified {
		t.Fatalf("Status = %q, want verified (%s)", verified.Status, verified.Detail)
	}

	opinion := VerifyReply(dir, "a", "I think this is a good direction")
	if opinion.Status != EvidenceNone {
		t.Errorf("Status = %q, want none for a pure opinion", opinion.Status)
	}
}

func TestVerifyReply_EmptyDirOrTextIsNone(t *testing.T) {
	for _, tc := range []struct{ dir, text string }{
		{"", "HANDOFF out.md bytes=5"},
		{t.TempDir(), ""},
	} {
		if ev := VerifyReply(tc.dir, "a", tc.text); ev.Status != EvidenceNone {
			t.Errorf("VerifyReply(%q, %q) = %q, want none", tc.dir, tc.text, ev.Status)
		}
	}
}

func TestVerifyReply_VerifiedByReadBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	ev := VerifyReply(dir, "a", "done\nHANDOFF out.md bytes=5")
	if ev.Status != EvidenceVerified {
		t.Fatalf("Status = %q, want verified (%s)", ev.Status, ev.Detail)
	}
	if !strings.Contains(ev.Detail, "out.md") || !strings.Contains(ev.Detail, "5 B") {
		t.Errorf("Detail = %q, want the path and size", ev.Detail)
	}
	if len(ev.Receipts) != 1 || ev.Receipts[0].Bytes != 5 {
		t.Errorf("Receipts = %+v", ev.Receipts)
	}
}

func TestVerifyReply_WrongByteCountFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	ev := VerifyReply(dir, "a", "HANDOFF out.md bytes=99")
	if ev.Status != EvidenceFailed {
		t.Fatalf("Status = %q, want failed", ev.Status)
	}
	if ev.Detail == "" || !strings.Contains(ev.Detail, "99") {
		t.Errorf("Detail = %q, want the verifier's mismatch", ev.Detail)
	}
}

func TestVerifyReply_DuplicateOfAnotherOwnersDoneArtifact(t *testing.T) {
	dir := t.TempDir()
	if _, err := AppendClaim(dir, Claim{
		Task: "api", Owner: "a", Status: "done", Artifact: "out.md", Bytes: 5,
	}); err != nil {
		t.Fatalf("AppendClaim: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "out.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	ev := VerifyReply(dir, "b", "I did it too\nHANDOFF out.md bytes=5")
	if ev.Status != EvidenceDuplicate {
		t.Fatalf("Status = %q, want duplicate (%s)", ev.Status, ev.Detail)
	}
	if ev.Duplicate == nil || ev.Duplicate.Owner != "a" {
		t.Errorf("Duplicate = %+v, want @a's claim", ev.Duplicate)
	}
	if !strings.Contains(ev.Detail, "duplicate: out.md") || !strings.Contains(ev.Detail, "@a") {
		t.Errorf("Detail = %q", ev.Detail)
	}
}

// A claim needs a marker AND a target. A path quoted in passing is a
// reference, a denial is not a claim, and an opinion names neither.
func TestVerifyReply_ClaimNeedsAMarkerAndATarget(t *testing.T) {
	// The shape of a reply from a live pass: it names a path but says
	// nothing about writing it, and it must not raise the ⚠ row.
	const readOnly = "… I can see it at head 9e534c81ba1a with one untracked file, docs/rooms-live-check.md."

	cases := []struct {
		name string
		text string
		want EvidenceStatus
	}{
		{"path quoted in passing", readOnly, EvidenceNone},
		{"read-only mention of a path", "I read report.md and the numbers look right.", EvidenceNone},
		{"claim marker and a path", "Report written to report.md.", EvidenceClaimed},
		{"first-person delivery and a path", "I wrote the report in report.md", EvidenceClaimed},
		{"saved with a path", "Saved the summary as notes/summary.md", EvidenceClaimed},
		{"created with a path", "created docs/plan.md for the team", EvidenceClaimed},
		{"first-person delivery without a path", "I generated the changelog", EvidenceClaimed},
		{"curly apostrophe denial", "I didn\u2019t write report.md yet", EvidenceNone},
		{"denial: did not write", "I did not write report.md", EvidenceNone},
		{"denial: didn't write", "I didn't write report.md, only read it", EvidenceNone},
		{"denial: haven't written", "I haven't written report.md yet", EvidenceNone},
		{"denial: not saved", "report.md is not saved yet", EvidenceNone},
		{"denial: no file written", "no file written; plan.md is still a draft", EvidenceNone},
		{"marker inside a longer word", "the unsaved buffer in report.md", EvidenceNone},
		{"opinion with no marker and no path", "I think this is a good direction", EvidenceNone},
		{"readiness adjective next to a path", "but today the important thing is the run itself, not adding this page; the document is then a single edit on the finished material `docs/rooms-live-check.md`.", EvidenceNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := VerifyReply(t.TempDir(), "a", tc.text)
			if ev.Status != tc.want {
				t.Fatalf("Status = %q, want %q (%s)", ev.Status, tc.want, ev.Detail)
			}
		})
	}
}

// Polish is kept as an additional language set: rooms have been run with
// Polish-speaking members, and their claims and denials must still be read.
func TestVerifyReply_PolishMarkersStillWork(t *testing.T) {
	cases := []struct {
		name string
		text string
		want EvidenceStatus
	}{
		{"first-person delivery and a path", "zapisałem raport w report.md", EvidenceClaimed},
		{"denial", "nie zapisałem pliku report.md", EvidenceNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := VerifyReply(t.TempDir(), "a", tc.text)
			if ev.Status != tc.want {
				t.Fatalf("Status = %q, want %q (%s)", ev.Status, tc.want, ev.Detail)
			}
		})
	}
}

func TestVerifyReply_ClaimedDetailIsEnglish(t *testing.T) {
	ev := VerifyReply(t.TempDir(), "a", "I wrote report.md")
	if ev.Status != EvidenceClaimed {
		t.Fatalf("Status = %q, want claimed", ev.Status)
	}
	if ev.Detail != "write declared without confirmation — no HANDOFF" {
		t.Errorf("Detail = %q", ev.Detail)
	}
}
