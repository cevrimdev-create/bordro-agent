package release

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyFileAcceptsCandidateAndRejectsReleasedRequirement(t *testing.T) {
	path, manifest := releaseFixture(t)
	verified, err := VerifyFile(path, false)
	if err != nil {
		t.Fatalf("verify candidate: %v", err)
	}
	if verified.Status != StatusCandidate || verified.Config().ArtifactSHA256 != manifest.Artifact.RuleSetSHA256 {
		t.Fatalf("unexpected verified manifest: %#v", verified)
	}
	if _, err := VerifyFile(path, true); err == nil || !strings.Contains(err.Error(), "manifest is not released") {
		t.Fatalf("got error %v, want not released", err)
	}
}

func TestVerifyFileRejectsDigestMismatch(t *testing.T) {
	path, manifest := releaseFixture(t)
	manifest.Artifact.RuleSetSHA256 = strings.Repeat("0", 64)
	writeManifest(t, path, manifest)
	if _, err := VerifyFile(path, false); err == nil || !strings.Contains(err.Error(), "does not match exact config bytes") {
		t.Fatalf("got error %v, want digest mismatch", err)
	}
}

func TestVerifyFileRequiresBothApprovalsForReleasedStatus(t *testing.T) {
	path, manifest := releaseFixture(t)
	manifest.Status = StatusReleased
	manifest.Approvals.Accounting = Approval{Status: ApprovalApproved, ApprovedBy: "accounting-role", ApprovedAt: "2026-08-04T08:00:00Z"}
	writeManifest(t, path, manifest)
	if _, err := VerifyFile(path, false); err == nil || !strings.Contains(err.Error(), "requires legal approval") {
		t.Fatalf("got error %v, want missing legal approval", err)
	}

	manifest.Approvals.Legal = Approval{Status: ApprovalApproved, ApprovedBy: "legal-role", ApprovedAt: "2026-08-04T08:05:00Z"}
	writeManifest(t, path, manifest)
	if _, err := VerifyFile(path, true); err != nil {
		t.Fatalf("verify released manifest: %v", err)
	}
}

func TestVerifyFileRejectsArtifactOutsideConfigDirectory(t *testing.T) {
	path, manifest := releaseFixture(t)
	manifest.Artifact.Path = "../../outside.json"
	writeManifest(t, path, manifest)
	if _, err := VerifyFile(path, false); err == nil || !strings.Contains(err.Error(), "must stay inside the config directory") {
		t.Fatalf("got error %v, want path boundary error", err)
	}
}

func releaseFixture(t *testing.T) (string, Manifest) {
	t.Helper()
	root := t.TempDir()
	releasesDir := filepath.Join(root, "releases")
	if err := os.Mkdir(releasesDir, 0o700); err != nil {
		t.Fatalf("make releases dir: %v", err)
	}
	source := filepath.Join("..", "..", "config", "tr-2026.12.json")
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read config fixture: %v", err)
	}
	artifactPath := filepath.Join(root, "tr-2026.12.json")
	if err := os.WriteFile(artifactPath, data, 0o600); err != nil {
		t.Fatalf("write config fixture: %v", err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	manifest := Manifest{
		SchemaVersion: "1",
		Status:        StatusCandidate,
		CreatedAt:     "2026-08-04",
		Artifact: Artifact{
			Path:           "../tr-2026.12.json",
			ProfileID:      "tr-private-4a",
			RuleSetVersion: "tr-2026.12",
			RuleSetSHA256:  digest,
		},
		Approvals: ApprovalSet{
			Accounting: Approval{Status: ApprovalPending},
			Legal:      Approval{Status: ApprovalPending},
		},
	}
	path := filepath.Join(releasesDir, "tr-2026.12.release.json")
	writeManifest(t, path, manifest)
	return path, manifest
}

func writeManifest(t *testing.T, path string, manifest Manifest) {
	t.Helper()
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}
