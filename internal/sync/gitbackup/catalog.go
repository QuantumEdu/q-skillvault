package gitbackup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/quantum-6/skillvault/internal/version"
)

const projectDumpColumns = "id name slug description status created_at updated_at"
const entryDumpColumns = "id name title slug type description content summary body_optional purpose status project_id artifact_id external_ref vars tags_denorm active created_at updated_at"

type catalogRow map[string]any

func (row catalogRow) text(field string) string {
	value, _ := row[field].(string)
	return value
}

func readCatalogRows(ctx context.Context, conn queryer, table, fields, order string) ([]catalogRow, error) {
	columns := strings.Fields(fields)
	if fields == "" {
		var err error
		columns, err = tableColumns(ctx, conn, table)
		if err != nil {
			return nil, err
		}
	}
	projection := make([]string, 0, len(columns))
	for _, column := range columns {
		name := identifier(column)
		if strings.HasSuffix(column, "_at") {
			name = "CAST(" + name + " AS TEXT)"
		}
		projection = append(projection, name)
	}
	rows, err := conn.QueryContext(ctx, "SELECT "+strings.Join(projection, ",")+" FROM "+table+" ORDER BY "+order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []catalogRow{}
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		row := make(catalogRow, len(columns))
		for i, name := range columns {
			row[name] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func writeJSON(root *os.Root, path string, value any) error {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return root.WriteFile(path, body.Bytes(), 0600)
}

// catalogResult describes a generated catalog for the backup commit message.
type catalogResult struct {
	dated             string
	projects, entries int
}

func buildCatalog(ctx context.Context, root *os.Root, dbPath string, now time.Time) (catalogResult, error) {
	conn, err := openDatabase(dbPath, "ro")
	if err != nil {
		return catalogResult{}, err
	}
	defer conn.Close()
	projects, err := readCatalogRows(ctx, conn, "projects", "", "id")
	if err != nil {
		return catalogResult{}, err
	}
	entries, err := readCatalogRows(ctx, conn, "entries", "", "id")
	if err != nil {
		return catalogResult{}, err
	}
	tags, err := readCatalogRows(ctx, conn, "tags", "", "id")
	if err != nil {
		return catalogResult{}, err
	}
	entryTags, err := readCatalogRows(ctx, conn, "entry_tags", "", "entry_id, tag")
	if err != nil {
		return catalogResult{}, err
	}
	for _, dir := range []string{"data/entries", "exports"} {
		if err := root.MkdirAll(dir, 0700); err != nil {
			return catalogResult{}, err
		}
	}
	for _, dump := range []struct {
		path   string
		rows   []catalogRow
		fields string
	}{
		{"data/projects.json", projects, projectDumpColumns},
		{"data/entries.json", entries, entryDumpColumns},
	} {
		projected := make([]catalogRow, 0, len(dump.rows))
		fields := strings.Fields(dump.fields)
		for _, row := range dump.rows {
			selected := make(catalogRow, len(fields))
			for _, name := range fields {
				selected[name] = row[name]
			}
			projected = append(projected, selected)
		}
		if err := writeJSON(root, dump.path, projected); err != nil {
			return catalogResult{}, err
		}
	}
	tagByEntry := make(map[string][]string)
	for _, row := range entryTags {
		id := row.text("entry_id")
		tagByEntry[id] = append(tagByEntry[id], row.text("tag"))
	}
	files, err := exportMarkdown(root, entries, tagByEntry)
	if err != nil {
		return catalogResult{}, err
	}
	var artifacts, workflows int
	err = conn.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM artifacts), (SELECT count(*) FROM workflows)").Scan(&artifacts, &workflows)
	if err != nil {
		return catalogResult{}, err
	}
	readme := catalogReadme(projects, entries, files, len(tags), artifacts, workflows, now)
	if err := root.WriteFile("README.md", []byte(readme), 0600); err != nil {
		return catalogResult{}, err
	}
	dated := "exports/skillvault-backup-" + now.Format("20060102-150405.000000000") + ".json"
	err = writeJSON(root, dated, map[string]any{
		"schema_version": 3,
		"app_version":    version.Display(),
		"exported_at":    now.UTC().Format(time.RFC3339Nano),
		"source":         "skillvault-sync",
		"data": map[string]any{
			"projects": projects, "entries": entries, "tags": tags, "entry_tags": entryTags,
		},
	})
	return catalogResult{dated: dated, projects: len(projects), entries: len(entries)}, err
}

var (
	invalidSlug = regexp.MustCompile(`[^a-z0-9áéíóúüñ-]+`)
	extraDashes = regexp.MustCompile(`-+`)
	unsafeName  = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)
)

func entryName(row catalogRow) string {
	for _, field := range []string{"title", "name", "id"} {
		if value := row.text(field); value != "" {
			return value
		}
	}
	return "entry"
}

func entrySlug(row catalogRow) string {
	slug := row.text("slug")
	if slug != "" && slug != "." && slug != ".." && !strings.HasSuffix(slug, ".") &&
		!strings.ContainsAny(slug, "/\\:*?\"<>|\x00\r\n") && !unsafeName.MatchString(slug) {
		return slug
	}
	slug = strings.ToLower(entryName(row))
	slug = strings.Join(strings.Fields(strings.ReplaceAll(slug, "_", " ")), "-")
	slug = strings.Trim(extraDashes.ReplaceAllString(invalidSlug.ReplaceAllString(slug, ""), "-"), "-")
	if slug == "" || unsafeName.MatchString(slug) {
		return "entry"
	}
	return slug
}

func exportMarkdown(root *os.Root, entries []catalogRow, tags map[string][]string) (map[string]string, error) {
	entries = append([]catalogRow(nil), entries...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].text("created_at") < entries[j].text("created_at") })
	files := make(map[string]string, len(entries))
	used := make(map[string]bool, len(entries))
	for _, row := range entries {
		id := row.text("id")
		slug := entrySlug(row)
		name := slug + ".md"
		for n := 1; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s-%d.md", slug, n)
		}
		used[strings.ToLower(name)] = true
		files[id] = name
		var markdown strings.Builder
		markdown.WriteString("---\n")
		fmt.Fprintf(&markdown, "id: %s\ntitle: %s\nslug: %s\ntype: %s\n",
			strconv.Quote(id), strconv.Quote(entryName(row)), strconv.Quote(slug), strconv.Quote(row.text("type")))
		for _, field := range []string{"project_id", "summary", "purpose", "status", "external_ref"} {
			if value := row.text(field); value != "" {
				fmt.Fprintf(&markdown, "%s: %s\n", field, strconv.Quote(value))
			}
		}
		if values := tags[id]; len(values) > 0 {
			encoded, err := json.Marshal(values)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&markdown, "tags: %s\n", encoded)
		}
		for _, field := range []string{"created_at", "updated_at"} {
			if value := row.text(field); value != "" {
				fmt.Fprintf(&markdown, "%s: %s\n", field, strconv.Quote(value))
			}
		}
		fmt.Fprintf(&markdown, "---\n%s\n", row.text("body_optional"))
		if err := root.WriteFile(filepath.Join("data", "entries", name), []byte(markdown.String()), 0600); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func catalogReadme(projects, entries []catalogRow, files map[string]string, tags, artifacts, workflows int, now time.Time) string {
	const tick = "`"
	var body strings.Builder
	body.WriteString("# SkillVault Backup (" + tick + "skill-vault-backp" + tick + ")\n\n")
	fmt.Fprintf(&body, "> **Última sincronización:** %s%s%s\n\n", tick, now.Format("2006-01-02 15:04:05"), tick)
	body.WriteString("## Resumen de Registros Respaldados\n\n| Tipo de Registro | Cantidad |\n|---|---:|\n")
	fmt.Fprintf(&body, "| Proyectos | %d |\n| Entradas | %d |\n| Etiquetas | %d |\n| Artefactos | %d |\n| Workflows | %d |\n\n",
		len(projects), len(entries), tags, artifacts, workflows)
	body.WriteString("## Detalle de Proyectos\n\n")
	names := make(map[string]string, len(projects))
	projects = append([]catalogRow(nil), projects...)
	sort.SliceStable(projects, func(i, j int) bool { return projects[i].text("name") < projects[j].text("name") })
	for _, row := range projects {
		names[row.text("id")] = row.text("name")
		fmt.Fprintf(&body, "### %s (%s%s%s)\n\n- **Slug:** %s | **Estado:** %s | **Creado:** %s\n",
			row.text("name"), tick, row.text("id"), tick, row.text("slug"), row.text("status"), row.text("created_at"))
		if description := row.text("description"); description != "" {
			fmt.Fprintf(&body, "- **Descripción:** %s\n", description)
		}
		body.WriteByte('\n')
	}
	body.WriteString("## Inventario de Entradas Recientes\n\n| Tipo | Título | Proyecto | Actualizado | Archivo Markdown |\n|---|---|---|---|---|\n")
	entries = append([]catalogRow(nil), entries...)
	sort.SliceStable(entries, func(i, j int) bool {
		return timestamp(entries[i].text("updated_at")).After(timestamp(entries[j].text("updated_at")))
	})
	escapeCell := strings.NewReplacer("|", "\\|", "\n", " ", "\r", "")
	for _, row := range entries {
		project := names[row.text("project_id")]
		if project == "" {
			project = "N/A"
		}
		name := files[row.text("id")]
		fmt.Fprintf(&body, "| %s | %s | %s | %s | [%s](data/entries/%s) |\n", escapeCell.Replace(row.text("type")),
			escapeCell.Replace(entryName(row)), escapeCell.Replace(project), escapeCell.Replace(row.text("updated_at")),
			escapeCell.Replace(name), url.PathEscape(name))
	}
	body.WriteString("\n## Estructura del Respaldo\n\n- `vault.db` contiene la base SQLite.\n- `data/` contiene los volcados JSON y archivos Markdown.\n- `exports/` contiene las exportaciones JSON fechadas.\n")
	body.WriteString("\n## Restauración\n\n`skillvault sync git apply --unified /ruta/al/respaldo/vault.db`\n")
	return body.String()
}
