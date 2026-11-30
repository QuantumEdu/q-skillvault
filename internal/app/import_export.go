package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/quantum-6/skillvault/internal/db"
	"github.com/quantum-6/skillvault/internal/domain"
	"github.com/quantum-6/skillvault/internal/security"
)

type VaultExportService struct {
	store         db.ImportExportStore
	artifactStore db.ArtifactStore
	entryStore    db.EntryStore
	projectStore  db.ProjectStore
	workflowStore db.WorkflowStore
}

type VaultImportService struct {
	store         db.ImportExportStore
	entryStore    db.EntryStore
	projectStore  db.ProjectStore
	artifactStore db.ArtifactStore
	auditor       *security.Auditor
}

type ExportVaultInput struct {
	IncludeArtifacts bool
	OutputPath       string
}

func NewVaultExportService(
	store db.ImportExportStore,
	artifactStore db.ArtifactStore,
	entryStore db.EntryStore,
	projectStore db.ProjectStore,
	workflowStore db.WorkflowStore,
) *VaultExportService {
	return &VaultExportService{
		store:         store,
		artifactStore: artifactStore,
		entryStore:    entryStore,
		projectStore:  projectStore,
		workflowStore: workflowStore,
	}
}

// RemapRouteTargets updates references in a routing entry after importing its
// targets. Leave unchanged and invalid YAML as it was.
func RemapRouteTargets(body string, workflows, skills map[string]string) string {
	var document yaml.Node
	if yaml.Unmarshal([]byte(body), &document) != nil || len(document.Content) != 1 ||
		document.Content[0].Kind != yaml.MappingNode {
		return body
	}
	// Resolve the original destinations before changing any nodes that other
	// scenarios may inherit. A mapped identifier can itself be a source key.
	type routeTarget struct {
		node   *yaml.Node
		target RouteTarget
	}
	var targets []routeTarget
	for _, node := range routeNodes(document.Content[0]) {
		var target RouteTarget
		if node.Decode(&target) == nil {
			targets = append(targets, routeTarget{node: node, target: target})
		}
	}

	changed := false
	detachedAnchors := make(map[*yaml.Node]bool)
	for _, item := range targets {
		route, target := item.node, item.target
		for _, field := range []struct{ key, previous, replacement string }{
			{"workflow", target.Workflow, workflows[target.Workflow]},
			{"skill", target.Skill, skills[target.Skill]},
		} {
			if field.replacement == "" || field.replacement == field.previous {
				continue
			}
			if route.Kind == yaml.AliasNode {
				// Keep inherited fields when giving an aliased scenario its
				// own destination.
				alias := &yaml.Node{Kind: yaml.AliasNode, Value: route.Value, Alias: route.Alias}
				route.Kind, route.Tag, route.Value, route.Alias = yaml.MappingNode, "!!map", "", nil
				route.Content = []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!merge", Value: "<<"}, alias}
			}
			setRouteField(route, field.key, field.replacement, detachedAnchors)
			changed = true
		}
	}
	if changed {
		restoreScalarAnchors(&document, detachedAnchors)
		if remapped, err := yaml.Marshal(&document); err == nil {
			return string(remapped)
		}
	}
	return body
}

// A top-level merge can supply scenarios in addition to the explicit keys.
func routeNodes(root *yaml.Node) []*yaml.Node {
	var routes []*yaml.Node
	seen := make(map[*yaml.Node]bool)
	var visit func(*yaml.Node)
	visit = func(node *yaml.Node) {
		if node == nil || seen[node] {
			return
		}
		seen[node] = true
		switch node.Kind {
		case yaml.AliasNode:
			visit(node.Alias)
		case yaml.SequenceNode:
			for _, child := range node.Content {
				visit(child)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := node.Content[i], node.Content[i+1]
				if key.ShortTag() == "!!merge" {
					visit(value)
				} else {
					routes = append(routes, value)
				}
			}
		}
	}
	visit(root)
	return routes
}

func setRouteField(route *yaml.Node, key, replacement string, detachedAnchors map[*yaml.Node]bool) {
	for i := 0; i+1 < len(route.Content); i += 2 {
		var name string
		if route.Content[i].Decode(&name) == nil && name == key {
			value := route.Content[i+1]
			updated := *value
			updated.Kind, updated.Tag, updated.Value = yaml.ScalarNode, "!!str", replacement
			updated.Anchor, updated.Alias, updated.Content = "", nil, nil
			if value.Anchor != "" {
				detachedAnchors[value] = true
			}
			route.Content[i+1] = &updated
			return
		}
	}
	// An explicit key takes precedence over an inherited destination.
	route.Content = append(route.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: replacement})
}

// Define the original value at its first surviving alias if a route field
// replaced its anchor. Aliases elsewhere keep resolving to the old scalar.
func restoreScalarAnchors(node *yaml.Node, detached map[*yaml.Node]bool) {
	if len(detached) == 0 {
		return
	}
	if node.Kind == yaml.AliasNode && detached[node.Alias] {
		original := node.Alias
		node.Kind, node.Tag, node.Value, node.Style = original.Kind, original.Tag, original.Value, original.Style
		node.Anchor, node.Alias, node.Content = original.Anchor, nil, original.Content
		delete(detached, original)
	}
	for _, child := range node.Content {
		restoreScalarAnchors(child, detached)
	}
}

func NewVaultImportService(
	store db.ImportExportStore,
	entryStore db.EntryStore,
	projectStore db.ProjectStore,
	artifactStore db.ArtifactStore,
) *VaultImportService {
	return &VaultImportService{
		store:         store,
		entryStore:    entryStore,
		projectStore:  projectStore,
		artifactStore: artifactStore,
		auditor:       security.NewAuditor(),
	}
}

func (s *VaultImportService) SetAuditor(auditor *security.Auditor) {
	s.auditor = auditor
}

func (s *VaultExportService) Export(ctx context.Context, path string) error {
	return s.ExportVault(ctx, ExportVaultInput{OutputPath: path, IncludeArtifacts: true})
}

func (s *VaultExportService) ExportVault(ctx context.Context, input ExportVaultInput) error {
	data, err := s.store.ExportAll(ctx)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}

	if !input.IncludeArtifacts {
		data.Data.Artifacts = nil
	}
	jsonBytes, err := encodeSnapshot(data)
	if err != nil {
		return err
	}

	path := input.OutputPath
	if path == "" {
		path = "skillvault-export.json"
	}
	if err := writePrivateExport(path, jsonBytes); err != nil {
		return fmt.Errorf("write export file: %w", err)
	}

	return nil
}

func writePrivateExport(path string, data []byte) error {
	path, err := resolveExportPath(path)
	if err != nil {
		return fmt.Errorf("resolve export destination: %w", err)
	}

	// Split preserves the raw directory so CreateTemp and Rename use the
	// same filesystem path rules, including ".." through directory links.
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	} else if dir == filepath.VolumeName(dir) && name != "" {
		// Keep drive-relative Windows paths on the drive's current directory.
		dir += "."
	}
	file, err := os.CreateTemp(dir, ".skillvault-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Resolve links at the output path while allowing the final file to be absent.
func resolveExportPath(path string) (string, error) {
	for range 255 {
		info, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if os.IsNotExist(err) || info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}

		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if target == "" {
			return "", fmt.Errorf("empty symbolic link target")
		}
		if filepath.VolumeName(target) == "" && !os.IsPathSeparator(target[0]) {
			// Let the filesystem interpret ".." and directory links.
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		path = target
	}
	return "", fmt.Errorf("too many symbolic links")
}

func (s *VaultImportService) Import(ctx context.Context, path string) error {
	return s.ImportWithPrefixAndAudit(ctx, path, "", false)
}

func (s *VaultImportService) ImportWithPrefix(ctx context.Context, path string, prefix string) error {
	return s.ImportWithPrefixAndAudit(ctx, path, prefix, false)
}

// ImportWithPrefixAndAudit reads a JSON file (bare VaultExport or VaultPackExport)
// and imports its contents. If strictAudit is true, the payload is audited first
// and import is rejected if critical or high severity security findings exist.
func (s *VaultImportService) ImportWithPrefixAndAudit(ctx context.Context, path string, prefix string, strictAudit bool) error {
	return s.ImportFile(ctx, path, prefix, false, strictAudit)
}

// ImportFile imports a snapshot, optionally requiring the skill pack envelope.
func (s *VaultImportService) ImportFile(ctx context.Context, path, prefix string, requirePack, strictAudit bool) error {
	jsonBytes, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read import file: %w", err)
	}

	if strictAudit {
		report, err := s.auditor.AuditPack(jsonBytes)
		if err != nil {
			return fmt.Errorf("security audit pre-check error: %w", err)
		}
		if !report.Passed {
			return fmt.Errorf("security audit failed (%d critical, %d high findings): import blocked by --strict-audit", report.CriticalCount, report.HighCount)
		}
	}

	// Detect pack format: try unmarshalling as pack first.
	var pack domain.VaultPackExport
	if err := json.Unmarshal(jsonBytes, &pack); err == nil && pack.Pack.PackID != "" {
		data := pack.Data
		if prefix != "" {
			applyPrefix(prefix, &data.Data)
		}
		return s.ImportVault(ctx, data)
	}
	if requirePack {
		return fmt.Errorf("expected a skill pack with a pack ID")
	}

	// Fallback: bare VaultExport format (backward compatible).
	var data domain.VaultExport
	if err := json.Unmarshal(jsonBytes, &data); err != nil {
		return fmt.Errorf("parse import file: %w", err)
	}

	if prefix != "" {
		applyPrefix(prefix, &data.Data)
	}

	return s.ImportVault(ctx, data)
}

func (s *VaultImportService) ImportVault(ctx context.Context, data domain.VaultExport) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("validate snapshot: %w", err)
	}
	if err := security.RejectJSONSecrets(encoded); err != nil {
		return fmt.Errorf("snapshot import blocked: %w", err)
	}
	if err := s.resolveSlugConflicts(ctx, &data); err != nil {
		return fmt.Errorf("slug conflict resolution: %w", err)
	}

	if err := s.store.ImportAll(ctx, data); err != nil {
		return fmt.Errorf("import: %w", err)
	}

	return nil
}

func (s *VaultImportService) resolveSlugConflicts(ctx context.Context, data *domain.VaultExport) error {
	existingEntries, err := s.entryStore.List(ctx, domain.EntryFilter{IncludeArchived: true})
	if err != nil {
		return fmt.Errorf("list existing entries: %w", err)
	}
	slugMap := make(map[string]string)
	for _, e := range existingEntries {
		slugMap[strings.ToLower(e.Entry.Slug)] = e.Entry.ID
	}
	for i, e := range data.Data.Entries {
		if e.Slug == "" {
			continue
		}
		if existingID, exists := slugMap[strings.ToLower(e.Slug)]; exists && existingID != e.ID {
			data.Data.Entries[i].Slug = resolveConflictSlug(e.Slug)
		}
	}

	existingProjects, err := s.projectStore.List(ctx, true)
	if err != nil {
		return fmt.Errorf("list existing projects: %w", err)
	}
	projSlugMap := make(map[string]string)
	for _, p := range existingProjects {
		projSlugMap[strings.ToLower(p.Slug)] = p.ID
	}
	for i, p := range data.Data.Projects {
		if p.Slug == "" {
			continue
		}
		if existingID, exists := projSlugMap[strings.ToLower(p.Slug)]; exists && existingID != p.ID {
			data.Data.Projects[i].Slug = resolveConflictSlug(p.Slug)
		}
	}

	return nil
}

func (s *VaultExportService) ExportJSON(ctx context.Context) ([]byte, error) {
	data, err := s.store.ExportAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}

	return encodeSnapshot(data)
}

func encodeSnapshot(data domain.VaultExport) ([]byte, error) {
	jsonBytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	if err := security.RejectJSONSecrets(jsonBytes); err != nil {
		return nil, fmt.Errorf("snapshot export blocked: %w", err)
	}
	return jsonBytes, nil
}

func resolveConflictSlug(slug string) string {
	b := make([]byte, 3)
	rand.Read(b)
	return slug + "-import-" + hex.EncodeToString(b)
}

// applyPrefix prepends the given prefix to all ID fields across every
// entity slice in VaultData. This is used during pack import to namespace
// imported entities and avoid collisions with existing content.
// If prefix is empty, this is a no-op.
func applyPrefix(prefix string, data *domain.VaultData) {
	if prefix == "" {
		return
	}
	data.ImportNamespace = prefix
	entryRefs := make(map[string]string, len(data.Entries)*2)
	for _, entry := range data.Entries {
		slug := entry.Slug
		if slug == "" {
			slug = entry.Title
		}
		if _, exists := entryRefs[slug]; slug != "" && !exists {
			entryRefs[slug] = prefix + entry.ID
		}
		entryRefs[entry.ID] = prefix + entry.ID
	}
	workflowRefs := make(map[string]string, len(data.Workflows)*2)
	for _, workflow := range data.Workflows {
		slug := workflow.Slug
		if slug == "" {
			slug = workflow.Name
		}
		if _, exists := workflowRefs[slug]; slug != "" && !exists {
			workflowRefs[slug] = prefix + workflow.ID
		}
		workflowRefs[workflow.ID] = prefix + workflow.ID
	}
	if data.MemoryQuality != nil {
		quality := make(map[string]domain.MemoryQualityRecord, len(data.MemoryQuality))
		for id, record := range data.MemoryQuality {
			if record.SupersededBy != "" {
				record.SupersededBy = prefix + record.SupersededBy
			}
			quality[prefix+id] = record
		}
		data.MemoryQuality = quality
	}
	for i := range data.EntryVersions {
		data.EntryVersions[i].EntryID = prefix + data.EntryVersions[i].EntryID
		data.EntryVersions[i].VersionID = prefix + data.EntryVersions[i].VersionID
	}

	for i := range data.Entries {
		entry := &data.Entries[i]
		if entry.Slug == "" {
			entry.Slug = entry.Title
		}
		entry.Slug = prefix + entry.Slug
		entry.ID = prefix + entry.ID
		if entry.Type == domain.EntryTypeRouting {
			entry.BodyOptional = RemapRouteTargets(entry.BodyOptional, workflowRefs, entryRefs)
		}
		if data.Entries[i].ProjectID != nil {
			newPID := prefix + *data.Entries[i].ProjectID
			data.Entries[i].ProjectID = &newPID
		}
		if data.Entries[i].ArtifactID != nil {
			newAID := prefix + *data.Entries[i].ArtifactID
			data.Entries[i].ArtifactID = &newAID
		}
	}
	for i := range data.Projects {
		data.Projects[i].ID = prefix + data.Projects[i].ID
		if data.Projects[i].Slug == "" {
			data.Projects[i].Slug = data.Projects[i].Name
		}
		data.Projects[i].Slug = prefix + data.Projects[i].Slug
	}
	for i := range data.Artifacts {
		data.Artifacts[i].ID = prefix + data.Artifacts[i].ID
		if data.Artifacts[i].Slug == "" {
			data.Artifacts[i].Slug = data.Artifacts[i].Title
		}
		data.Artifacts[i].Slug = prefix + data.Artifacts[i].Slug
		if data.Artifacts[i].ProjectID != nil {
			newPID := prefix + *data.Artifacts[i].ProjectID
			data.Artifacts[i].ProjectID = &newPID
		}
		if data.Artifacts[i].SourceEntryID != nil {
			newSEID := prefix + *data.Artifacts[i].SourceEntryID
			data.Artifacts[i].SourceEntryID = &newSEID
		}
	}
	for i := range data.Workflows {
		workflow := &data.Workflows[i]
		if workflow.Slug == "" {
			workflow.Slug = workflow.Name
		}
		workflow.Slug = prefix + workflow.Slug
		workflow.ID = prefix + workflow.ID
	}
	for i := range data.WorkflowSteps {
		data.WorkflowSteps[i].WorkflowID = prefix + data.WorkflowSteps[i].WorkflowID
		if mapped := entryRefs[data.WorkflowSteps[i].EntrySlug]; mapped != "" {
			data.WorkflowSteps[i].EntrySlug = mapped
		}
	}
	for i := range data.Series {
		data.Series[i].ID = prefix + data.Series[i].ID
		if data.Series[i].Slug == "" {
			data.Series[i].Slug = data.Series[i].Name
		}
		data.Series[i].Slug = prefix + data.Series[i].Slug
	}
	for i := range data.SeriesEntries {
		data.SeriesEntries[i].SeriesID = prefix + data.SeriesEntries[i].SeriesID
		data.SeriesEntries[i].EntryID = prefix + data.SeriesEntries[i].EntryID
	}
	for i := range data.EntryTags {
		data.EntryTags[i].EntryID = prefix + data.EntryTags[i].EntryID
	}
	for i := range data.EntryLinks {
		data.EntryLinks[i].FromEntryID = prefix + data.EntryLinks[i].FromEntryID
		data.EntryLinks[i].ToEntryID = prefix + data.EntryLinks[i].ToEntryID
	}
	for i := range data.WorkflowRuns {
		data.WorkflowRuns[i].ID = prefix + data.WorkflowRuns[i].ID
		data.WorkflowRuns[i].WorkflowID = prefix + data.WorkflowRuns[i].WorkflowID
	}
	for i := range data.WorkflowRunSteps {
		data.WorkflowRunSteps[i].ID = prefix + data.WorkflowRunSteps[i].ID
		data.WorkflowRunSteps[i].RunID = prefix + data.WorkflowRunSteps[i].RunID
		data.WorkflowRunSteps[i].EntryID = prefix + data.WorkflowRunSteps[i].EntryID
	}
}
