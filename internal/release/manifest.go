package release

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/rules"
)

const (
	StatusCandidate = "candidate"
	StatusReleased  = "released"

	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
)

type Manifest struct {
	SchemaVersion string      `json:"schema_version"`
	Status        string      `json:"status"`
	CreatedAt     string      `json:"created_at"`
	Artifact      Artifact    `json:"artifact"`
	Approvals     ApprovalSet `json:"approvals"`
	Rollback      *Artifact   `json:"rollback,omitempty"`
	Notes         string      `json:"notes,omitempty"`
	manifestPath  string
	config        rules.Config
	rollback      *rules.Config
}

type Artifact struct {
	Path           string `json:"path"`
	ProfileID      string `json:"profile_id"`
	RuleSetVersion string `json:"rule_set_version"`
	RuleSetSHA256  string `json:"rule_set_sha256"`
}

type ApprovalSet struct {
	Accounting Approval `json:"accounting"`
	Legal      Approval `json:"legal"`
}

type Approval struct {
	Status     string `json:"status"`
	ApprovedBy string `json:"approved_by,omitempty"`
	ApprovedAt string `json:"approved_at,omitempty"`
}

func VerifyFile(path string, requireReleased bool) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read release manifest %q: %w", path, err)
	}

	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode release manifest %q: %w", path, err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("manifest must contain exactly one JSON object")
		}
		return Manifest{}, fmt.Errorf("decode release manifest %q: trailing data: %w", path, err)
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("resolve release manifest %q: %w", path, err)
	}
	manifest.manifestPath = absPath
	if err := manifest.validate(requireReleased); err != nil {
		return Manifest{}, fmt.Errorf("validate release manifest %q: %w", path, err)
	}
	return manifest, nil
}

func (m Manifest) Config() rules.Config {
	return m.config
}

func (m Manifest) RollbackConfig() (rules.Config, bool) {
	if m.rollback == nil {
		return rules.Config{}, false
	}
	return *m.rollback, true
}

func (m *Manifest) validate(requireReleased bool) error {
	var problems []string
	if m.SchemaVersion != "1" {
		problems = append(problems, `schema_version must be "1"`)
	}
	if m.Status != StatusCandidate && m.Status != StatusReleased {
		problems = append(problems, `status must be "candidate" or "released"`)
	}
	if _, err := time.Parse("2006-01-02", m.CreatedAt); err != nil {
		problems = append(problems, "created_at must be YYYY-MM-DD")
	}
	problems = append(problems, validateApproval("approvals.accounting", m.Approvals.Accounting)...)
	problems = append(problems, validateApproval("approvals.legal", m.Approvals.Legal)...)
	if m.Status == StatusReleased {
		if m.Approvals.Accounting.Status != ApprovalApproved {
			problems = append(problems, "released manifest requires accounting approval")
		}
		if m.Approvals.Legal.Status != ApprovalApproved {
			problems = append(problems, "released manifest requires legal approval")
		}
	}
	if requireReleased && m.Status != StatusReleased {
		problems = append(problems, "manifest is not released")
	}

	configRoot := filepath.Dir(filepath.Dir(m.manifestPath))
	config, artifactProblems := m.verifyArtifact("artifact", m.Artifact, configRoot)
	problems = append(problems, artifactProblems...)
	if len(artifactProblems) == 0 {
		m.config = config
	}
	if m.Rollback != nil {
		rollback, rollbackProblems := m.verifyArtifact("rollback", *m.Rollback, configRoot)
		problems = append(problems, rollbackProblems...)
		if len(rollbackProblems) == 0 {
			m.rollback = &rollback
			if rollback.ProfileID != config.ProfileID {
				problems = append(problems, "rollback profile_id must match artifact profile_id")
			}
			if rollback.RuleSetVersion == config.RuleSetVersion {
				problems = append(problems, "rollback rule_set_version must differ from artifact")
			}
		}
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func (m Manifest) verifyArtifact(field string, artifact Artifact, configRoot string) (rules.Config, []string) {
	var problems []string
	if strings.TrimSpace(artifact.Path) == "" {
		return rules.Config{}, []string{field + ".path is required"}
	}
	if filepath.IsAbs(artifact.Path) {
		return rules.Config{}, []string{field + ".path must be relative"}
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(m.manifestPath), artifact.Path))
	relative, err := filepath.Rel(configRoot, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return rules.Config{}, []string{field + ".path must stay inside the config directory"}
	}
	config, err := rules.LoadFile(resolved)
	if err != nil {
		return rules.Config{}, []string{fmt.Sprintf("%s.path cannot be loaded: %v", field, err)}
	}
	if artifact.ProfileID != config.ProfileID {
		problems = append(problems, field+".profile_id does not match config")
	}
	if artifact.RuleSetVersion != config.RuleSetVersion {
		problems = append(problems, field+".rule_set_version does not match config")
	}
	if artifact.RuleSetSHA256 != config.ArtifactSHA256 {
		problems = append(problems, field+".rule_set_sha256 does not match exact config bytes")
	}
	return config, problems
}

func validateApproval(field string, approval Approval) []string {
	if approval.Status != ApprovalPending && approval.Status != ApprovalApproved {
		return []string{field + `.status must be "pending" or "approved"`}
	}
	if approval.Status == ApprovalPending {
		if approval.ApprovedBy != "" || approval.ApprovedAt != "" {
			return []string{field + " pending approval cannot contain approved_by or approved_at"}
		}
		return nil
	}
	var problems []string
	if strings.TrimSpace(approval.ApprovedBy) == "" {
		problems = append(problems, field+".approved_by is required")
	}
	if _, err := time.Parse(time.RFC3339, approval.ApprovedAt); err != nil {
		problems = append(problems, field+".approved_at must be RFC3339")
	}
	return problems
}
