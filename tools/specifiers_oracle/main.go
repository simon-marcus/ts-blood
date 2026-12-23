// Oracle for differential checks of internal/modulespecifiers against the Go implementation.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	ijson "github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/modulespecifiers"
	"github.com/microsoft/TypeScript/tsc/internal/packagejson"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/symlinks"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// --- case format (shared with the Blood oracle) ---

type ImportCase struct {
	Text     string  `json:"text"`
	Resolved *string `json:"resolved"`
	Mode     int     `json:"mode"`
}

type FileCase struct {
	Path    string       `json:"path"`
	TextHex string       `json:"text_hex"`
	Imports []ImportCase `json:"imports"`
	IsJS    bool         `json:"is_js"`
}

type SymlinkCase struct {
	Link   string `json:"link"`
	Target string `json:"target"`
}

type PathEntry struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type OptionsCase struct {
	Module                           int         `json:"module"`
	ModuleResolution                 int         `json:"module_resolution"`
	Target                           int         `json:"target"`
	Jsx                              int         `json:"jsx"`
	AllowImportingTsExtensions       *bool       `json:"allow_importing_ts_extensions"`
	RewriteRelativeImportExtensions  *bool       `json:"rewrite_relative_import_extensions"`
	ResolvePackageJsonExports        *bool       `json:"resolve_package_json_exports"`
	ResolvePackageJsonImports        *bool       `json:"resolve_package_json_imports"`
	ResolveJsonModule                *bool       `json:"resolve_json_module"`
	NoDtsResolution                  *bool       `json:"no_dts_resolution"`
	Strict                           *bool       `json:"strict"`
	AllowJs                          *bool       `json:"allow_js"`
	CheckJs                          *bool       `json:"check_js"`
	Composite                        *bool       `json:"composite"`
	Declaration                      *bool       `json:"declaration"`
	DeclarationMap                   *bool       `json:"declaration_map"`
	EmitDeclarationOnly              *bool       `json:"emit_declaration_only"`
	CustomConditions                 []string    `json:"custom_conditions"`
	ModuleSuffixes                   []string    `json:"module_suffixes"`
	Paths                            *[]PathEntry `json:"paths"`
	PathsBasePath                    string      `json:"paths_base_path"`
	BaseUrl                          string      `json:"base_url"`
	ConfigFilePath                   string      `json:"config_file_path"`
	RootDirs                         []string    `json:"root_dirs"`
	OutDir                           string      `json:"out_dir"`
	DeclarationDir                   string      `json:"declaration_dir"`
	AllowsArbitraryExtensions        *bool       `json:"allow_arbitrary_extensions"`
}

type PairCase struct {
	Importing       string   `json:"importing"`
	Target          string   `json:"target"`
	RelativePref    int      `json:"relative_pref"`
	EndingPref      int      `json:"ending_pref"`
	OverrideMode    int      `json:"override_import_mode"`
	ForAutoImports  bool     `json:"for_auto_imports"`
	ExcludeRegexes  []string `json:"exclude_regexes"`
}

type Case struct {
	ID            int            `json:"id"`
	Base          string         `json:"base"`
	CommonSource  string         `json:"common_source_directory"`
	CaseSensitive bool           `json:"case_sensitive"`
	Files         []FileCase     `json:"files"`
	Symlinks      []SymlinkCase  `json:"symlinks"`
	Options       OptionsCase    `json:"options"`
	Pairs         []PairCase     `json:"pairs"`
}

func triPtr(t core.Tristate) *bool {
	switch t {
	case core.TSTrue:
		v := true
		return &v
	case core.TSFalse:
		v := false
		return &v
	}
	return nil
}

func tri(p *bool) core.Tristate {
	if p == nil {
		return core.TSUnknown
	}
	if *p {
		return core.TSTrue
	}
	return core.TSFalse
}

func boolString(b bool) string { return strconv.FormatBool(b) }

func optionsFromCase(o OptionsCase) *core.CompilerOptions {
	opts := &core.CompilerOptions{
		Module:                          core.ModuleKind(o.Module),
		ModuleResolution:                core.ModuleResolutionKind(o.ModuleResolution),
		Target:                          core.ScriptTarget(o.Target),
		Jsx:                             core.JsxEmit(o.Jsx),
		AllowImportingTsExtensions:      tri(o.AllowImportingTsExtensions),
		RewriteRelativeImportExtensions: tri(o.RewriteRelativeImportExtensions),
		ResolvePackageJsonExports:       tri(o.ResolvePackageJsonExports),
		ResolvePackageJsonImports:       tri(o.ResolvePackageJsonImports),
		ResolveJsonModule:               tri(o.ResolveJsonModule),
		NoDtsResolution:                 tri(o.NoDtsResolution),
		Strict:                          tri(o.Strict),
		AllowJs:                         tri(o.AllowJs),
		CheckJs:                         tri(o.CheckJs),
		Composite:                       tri(o.Composite),
		Declaration:                     tri(o.Declaration),
		DeclarationMap:                  tri(o.DeclarationMap),
		EmitDeclarationOnly:             tri(o.EmitDeclarationOnly),
		CustomConditions:                o.CustomConditions,
		ModuleSuffixes:                  o.ModuleSuffixes,
		PathsBasePath:                   tspath.RootedDirectoryPath(o.PathsBasePath),
		BaseUrl:                         tspath.RootedDirectoryPath(o.BaseUrl),
		ConfigFilePath:                  tspath.RootedFilePath(o.ConfigFilePath),
		OutDir:                          tspath.RootedDirectoryPath(o.OutDir),
		DeclarationDir:                  tspath.RootedDirectoryPath(o.DeclarationDir),
		AllowArbitraryExtensions:        tri(o.AllowsArbitraryExtensions),
	}
	if o.Paths != nil {
		m := collections.NewOrderedMapWithSizeHint[string, []string](len(*o.Paths))
		for _, e := range *o.Paths {
			m.Set(e.Key, e.Values)
		}
		opts.Paths = m
	}
	for _, d := range o.RootDirs {
		opts.RootDirs = append(opts.RootDirs, tspath.RootedDirectoryPath(d))
	}
	return opts
}

func optionsToCase(opts *core.CompilerOptions) OptionsCase {
	o := OptionsCase{
		Module:                          int(opts.Module),
		ModuleResolution:                int(opts.ModuleResolution),
		Target:                          int(opts.Target),
		Jsx:                             int(opts.Jsx),
		AllowImportingTsExtensions:      triPtr(opts.AllowImportingTsExtensions),
		RewriteRelativeImportExtensions: triPtr(opts.RewriteRelativeImportExtensions),
		ResolvePackageJsonExports:       triPtr(opts.ResolvePackageJsonExports),
		ResolvePackageJsonImports:       triPtr(opts.ResolvePackageJsonImports),
		ResolveJsonModule:               triPtr(opts.ResolveJsonModule),
		NoDtsResolution:                 triPtr(opts.NoDtsResolution),
		Strict:                          triPtr(opts.Strict),
		AllowJs:                         triPtr(opts.AllowJs),
		CheckJs:                         triPtr(opts.CheckJs),
		Composite:                       triPtr(opts.Composite),
		Declaration:                     triPtr(opts.Declaration),
		DeclarationMap:                  triPtr(opts.DeclarationMap),
		EmitDeclarationOnly:             triPtr(opts.EmitDeclarationOnly),
		AllowsArbitraryExtensions:       triPtr(opts.AllowArbitraryExtensions),
		CustomConditions:                opts.CustomConditions,
		ModuleSuffixes:                  opts.ModuleSuffixes,
		PathsBasePath:                   string(opts.PathsBasePath),
		BaseUrl:                         string(opts.BaseUrl),
		ConfigFilePath:                  string(opts.ConfigFilePath),
		OutDir:                          string(opts.OutDir),
		DeclarationDir:                  string(opts.DeclarationDir),
	}
	for _, d := range opts.RootDirs {
		o.RootDirs = append(o.RootDirs, string(d))
	}
	if opts.Paths != nil {
		entries := make([]PathEntry, 0, opts.Paths.Size())
		for i := 0; i < opts.Paths.Size(); i++ {
			k, v, _ := opts.Paths.EntryAt(i)
			entries = append(entries, PathEntry{Key: k, Values: v})
		}
		o.Paths = &entries
	}
	return o
}

// --- mock host and source file ---

type oracleSourceFile struct {
	fileName string
	pathKey  tspath.PathKey
	imports  []*ast.LiteralLikeNode
	isJS     bool
}

func (s *oracleSourceFile) PathKey() tspath.PathKey             { return s.pathKey }
func (s *oracleSourceFile) FileName() tspath.RootedFilePath     { return tspath.RootedFilePath(s.fileName) }
func (s *oracleSourceFile) Imports() []*ast.LiteralLikeNode     { return s.imports }
func (s *oracleSourceFile) IsJS() bool                          { return s.isJS }

type importMeta struct {
	hasResolved bool
	resolved    string
	mode        core.ResolutionMode
}

type oracleHost struct {
	opts       *core.CompilerOptions
	caseSens   tspath.CaseSensitivity
	base       string
	common     string
	files      map[string][]byte
	symlinks   *symlinks.KnownSymlinks
	symlinkMap []SymlinkCase
	importMeta map[*ast.Node]importMeta
	pkgCache   map[string]*packagejson.InfoCacheEntry
}

func newCaseSensitivity(b bool) tspath.CaseSensitivity {
	if b {
		return tspath.CaseSensitive
	}
	return tspath.CaseInsensitive
}

func (h *oracleHost) GetSymlinkCache() *symlinks.KnownSymlinks { return h.symlinks }
func (h *oracleHost) CommonSourceDirectory() tspath.RootedDirectoryPath {
	return tspath.RootedDirectoryPath(h.common)
}
func (h *oracleHost) ContentMapperExtensionForFileName(fileName tspath.RootedFilePath) string { return "" }
func (h *oracleHost) ContentMapperExtensionRewrites() []tspath.ExtensionRewrite              { return nil }
func (h *oracleHost) GetGlobalTypingsCacheLocation() tspath.RootedDirectoryPath             { return "" }
func (h *oracleHost) CaseSensitivity() tspath.CaseSensitivity                               { return h.caseSens }
func (h *oracleHost) BaseDirectory() tspath.RootedDirectoryPath {
	return tspath.RootedDirectoryPath(h.base)
}
func (h *oracleHost) GetProjectReferenceFromSource(path tspath.PathKey) *tsoptions.SourceOutputAndProjectReference {
	return nil
}
func (h *oracleHost) GetRedirectTargets(path tspath.PathKey) []tspath.RootedFilePath { return nil }
func (h *oracleHost) GetSourceOfProjectReferenceIfOutputIncluded(file ast.HasFileName) tspath.RootedFilePath {
	return file.FileName()
}
func (h *oracleHost) resolveSymlinkFile(path string) (string, bool) {
	if _, ok := h.files[path]; ok {
		return path, true
	}
	for _, s := range h.symlinkMap {
		if path == s.Link {
			if _, ok := h.files[s.Target]; ok {
				return s.Target, true
			}
		}
		if strings.HasPrefix(path, s.Link+"/") {
			mapped := s.Target + path[len(s.Link):]
			if _, ok := h.files[mapped]; ok {
				return mapped, true
			}
		}
	}
	return "", false
}
func (h *oracleHost) FileExists(path tspath.RootedFilePath) bool {
	_, ok := h.resolveSymlinkFile(string(path))
	return ok
}
func (h *oracleHost) nearestPackageFile(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	for {
		p := tspath.CombinePaths(dir, "package.json")
		if _, ok := h.files[string(p)]; ok {
			return string(p), true
		}
		parent := tspath.GetDirectoryPath(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
func (h *oracleHost) GetNearestAncestorDirectoryWithPackageJson(dirname tspath.RootedDirectoryPath) tspath.RootedDirectoryPath {
	p, ok := h.nearestPackageFile(string(dirname))
	if !ok {
		return ""
	}
	return tspath.RootedDirectoryPath(tspath.GetDirectoryPath(p))
}
func (h *oracleHost) GetPackageJsonInfo(pkgJsonPath tspath.RootedFilePath) *packagejson.InfoCacheEntry {
	key := string(pkgJsonPath)
	if e, ok := h.pkgCache[key]; ok {
		return e
	}
	data, ok := h.files[key]
	if !ok {
		return nil
	}
	fields, err := packagejson.Parse(data)
	dir := tspath.GetDirectoryPath(key)
	entry := &packagejson.InfoCacheEntry{
		PackageDirectory: packagejson.NewPackageDirectory(tspath.RootedDirectoryPath(dir), h.caseSens),
		DirectoryExists:  true,
		Contents: &packagejson.PackageJson{
			Fields:    fields,
			Parseable: err == nil,
		},
	}
	h.pkgCache[key] = entry
	return entry
}
func (h *oracleHost) packageMeta(fileName string) (string, string) {
	dir := tspath.GetDirectoryPath(fileName)
	pkgPath, ok := h.nearestPackageFile(dir)
	pkgDir := ""
	pkgType := ""
	if ok {
		pkgDir = tspath.GetDirectoryPath(pkgPath)
		if e := h.GetPackageJsonInfo(tspath.RootedFilePath(pkgPath)); e != nil && e.Contents != nil {
			if value, ok := e.Contents.Type.GetValue(); ok {
				pkgType = value
			}
		}
	}
	return pkgType, pkgDir
}
func (h *oracleHost) metaFor(fileName string) ast.SourceFileMetaData {
	pkgType, pkgDir := h.packageMeta(fileName)
	var packageJsonType string
	if pkgType != "" || true {
		// Re-read validity from Contents: packageMeta returns "" for absent or invalid, matching no value.
	}
	fp := tspath.RootedFilePath(fileName)
	mr := h.opts.GetModuleResolutionKind()
	special := fp.ExtensionIsOneOf([]string{
		tspath.ExtensionMts, tspath.ExtensionCts, tspath.ExtensionMjs, tspath.ExtensionCjs,
	})
	if pkgType != "" && ((!special && core.ModuleResolutionKindNode16 <= mr && mr <= core.ModuleResolutionKindNodeNext) ||
		fp.ContainsLowercaseDirectorySequence("/node_modules/")) {
		packageJsonType = pkgType
	}
	implied := ast.GetImpliedNodeFormatForFile(fp, packageJsonType)
	return ast.SourceFileMetaData{
		PackageJsonType:      packageJsonType,
		PackageJsonDirectory: tspath.RootedDirectoryPath(pkgDir),
		ImpliedNodeFormat:    implied,
	}
}
func importSyntaxAffectsModuleResolution(options *core.CompilerOptions) bool {
	mr := options.GetModuleResolutionKind()
	return core.ModuleResolutionKindNode16 <= mr && mr <= core.ModuleResolutionKindNodeNext ||
		options.GetResolvePackageJsonExports() || options.GetResolvePackageJsonImports()
}
func (h *oracleHost) GetDefaultResolutionModeForFile(file ast.HasFileName) core.ResolutionMode {
	if !importSyntaxAffectsModuleResolution(h.opts) {
		return core.ResolutionModeNone
	}
	return ast.GetImpliedNodeFormatForEmitWorker(file.FileName(), h.opts.GetEmitModuleKind(), h.metaFor(string(file.FileName())))
}
func (h *oracleHost) GetResolvedModuleFromModuleSpecifier(file ast.HasFileName, moduleSpecifier *ast.StringLiteralLike) *module.ResolvedModule {
	meta, ok := h.importMeta[moduleSpecifier]
	if !ok || !meta.hasResolved || meta.resolved == "" {
		return nil
	}
	return &module.ResolvedModule{
		ResolvedFileName: tspath.RootedFilePath(meta.resolved),
		ResolvedPath:     h.caseSens.PathKey(tspath.RootedPath(meta.resolved)),
	}
}
func (h *oracleHost) GetModeForUsageLocation(file ast.HasFileName, moduleSpecifier *ast.StringLiteralLike) core.ResolutionMode {
	meta, ok := h.importMeta[moduleSpecifier]
	if !ok {
		return core.ResolutionModeNone
	}
	return meta.mode
}

// --- run ---

func relPref(v int) modulespecifiers.ImportModuleSpecifierPreference {
	switch v {
	case 1:
		return modulespecifiers.ImportModuleSpecifierPreferenceShortest
	case 2:
		return modulespecifiers.ImportModuleSpecifierPreferenceProjectRelative
	case 3:
		return modulespecifiers.ImportModuleSpecifierPreferenceRelative
	case 4:
		return modulespecifiers.ImportModuleSpecifierPreferenceNonRelative
	}
	return modulespecifiers.ImportModuleSpecifierPreferenceNone
}

func endPref(v int) modulespecifiers.ImportModuleSpecifierEndingPreference {
	switch v {
	case 1:
		return modulespecifiers.ImportModuleSpecifierEndingPreferenceAuto
	case 2:
		return modulespecifiers.ImportModuleSpecifierEndingPreferenceMinimal
	case 3:
		return modulespecifiers.ImportModuleSpecifierEndingPreferenceIndex
	case 4:
		return modulespecifiers.ImportModuleSpecifierEndingPreferenceJs
	}
	return modulespecifiers.ImportModuleSpecifierEndingPreferenceNone
}

func kindName(k modulespecifiers.ResultKind) string {
	switch k {
	case modulespecifiers.ResultKindNodeModules:
		return "NodeModules"
	case modulespecifiers.ResultKindPaths:
		return "Paths"
	case modulespecifiers.ResultKindRedirect:
		return "Redirect"
	case modulespecifiers.ResultKindRelative:
		return "Relative"
	case modulespecifiers.ResultKindAmbient:
		return "Ambient"
	}
	return "None"
}

func run(casesPath string) error {
	f, err := os.Open(casesPath)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 128*1024*1024)
	w := bufio.NewWriterSize(os.Stdout, 1024*1024)
	defer w.Flush()
	factory := ast.NewNodeFactory(ast.NodeFactoryHooks{})
	for sc.Scan() {
		line := sc.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var c Case
		if err := json.Unmarshal(line, &c); err != nil {
			return fmt.Errorf("case decode: %w", err)
		}
		opts := optionsFromCase(c.Options)
		cs := newCaseSensitivity(c.CaseSensitive)
		host := &oracleHost{
			opts:       opts,
			caseSens:   cs,
			base:       c.Base,
			common:     c.CommonSource,
			files:      make(map[string][]byte, len(c.Files)),
			symlinks:   symlinks.NewKnownSymlinks(cs),
			symlinkMap: c.Symlinks,
			importMeta: make(map[*ast.Node]importMeta),
			pkgCache:   make(map[string]*packagejson.InfoCacheEntry),
		}
		if host.common == "" {
			host.common = c.Base
		}
		sources := make(map[string]*oracleSourceFile, len(c.Files))
		for _, fc := range c.Files {
			text, err := hex.DecodeString(fc.TextHex)
			if err != nil {
				return fmt.Errorf("text hex: %w", err)
			}
			host.files[fc.Path] = text
			sf := &oracleSourceFile{
				fileName: fc.Path,
				pathKey:  cs.PathKey(tspath.RootedPath(fc.Path)),
				isJS:     fc.IsJS,
			}
			for _, imp := range fc.Imports {
				node := factory.NewStringLiteral(imp.Text, ast.TokenFlagsNone)
				sf.imports = append(sf.imports, node)
				meta := importMeta{mode: core.ModuleKind(imp.Mode)}
				if imp.Resolved != nil && *imp.Resolved != "" {
					meta.hasResolved = true
					meta.resolved = *imp.Resolved
				}
				host.importMeta[node] = meta
			}
			sources[fc.Path] = sf
		}
		for _, sl := range c.Symlinks {
			link := sl.Link
			host.symlinks.SetDirectory(
				tspath.RootedDirectoryPath(link),
				cs.PathKey(tspath.RootedPath(link)),
				&symlinks.KnownDirectoryLink{
					Real:     tspath.RootedDirectoryPath(sl.Target),
					RealPath: cs.PathKey(tspath.RootedPath(sl.Target)),
				},
			)
		}
		for pi, p := range c.Pairs {
			src := sources[p.Importing]
			if src == nil {
				return fmt.Errorf("missing importing file %q in case %d", p.Importing, c.ID)
			}
			prefs := modulespecifiers.UserPreferences{
				ImportModuleSpecifierPreference:   relPref(p.RelativePref),
				ImportModuleSpecifierEnding:       endPref(p.EndingPref),
				AutoImportSpecifierExcludeRegexes: p.ExcludeRegexes,
			}
			optsCase := modulespecifiers.ModuleSpecifierOptions{
				OverrideImportMode: core.ModuleKind(p.OverrideMode),
			}
			specifiers, kind := modulespecifiers.GetModuleSpecifiersForFileWithInfo(
				src,
				tspath.RootedFilePath(p.Target),
				opts,
				host,
				prefs,
				optsCase,
				p.ForAutoImports,
			)
			var b strings.Builder
			b.WriteString(strconv.Itoa(c.ID))
			b.WriteByte('\t')
			b.WriteString(strconv.Itoa(pi))
			b.WriteByte('\t')
			b.WriteString(kindName(kind))
			b.WriteByte('\t')
			b.WriteString(strconv.Itoa(len(specifiers)))
			for _, s := range specifiers {
				b.WriteByte('\t')
				b.WriteString(hex.EncodeToString([]byte(s)))
			}
			b.WriteByte('\n')
			if _, err := w.WriteString(b.String()); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

// --- genpack: convert out/cases.pack cases with node_modules to the shared case format ---

type packFile struct {
	data  []byte
	index map[string][2]int64
	base  int64
}

func readFieldHeader(r *bufio.Reader) (string, int, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", 0, err
	}
	line = strings.TrimSuffix(line, "\n")
	parts := strings.Split(line, " ")
	if len(parts) != 3 || parts[0] != "@field" {
		return "", 0, fmt.Errorf("bad field header %q", line)
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		return "", 0, err
	}
	return parts[1], n, nil
}

func readField(r *bufio.Reader) (string, []byte, error) {
	name, n, err := readFieldHeader(r)
	if err != nil {
		return "", nil, err
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", nil, err
	}
	nl, err := r.ReadByte()
	if err != nil || nl != '\n' {
		return "", nil, fmt.Errorf("missing field newline")
	}
	return name, buf, nil
}

func openPack(path string) (*packFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := bufio.NewReader(bytes.NewReader(data))
	stage, stageVal, err := readField(r)
	if err != nil {
		return nil, err
	}
	if stage != "stage" {
		return nil, fmt.Errorf("expected stage, got %q", stage)
	}
	_ = stageVal
	name, indexVal, err := readField(r)
	if err != nil {
		return nil, err
	}
	if name != "index" {
		return nil, fmt.Errorf("expected index, got %q", name)
	}
	// base is the current offset after the index field and its newline. bufio.Reader
	// has buffered bytes, so compute from consumed count instead.
	base := int64(len(data) - r.Buffered() - len(indexVal) - 1)
	_ = base
	// Find the index payload directly in data to get the exact end offset.
	header1 := "@field stage " + strconv.Itoa(len(stageVal)) + "\n"
	header2 := "@field index " + strconv.Itoa(len(indexVal)) + "\n"
	base = int64(len(header1) + len(stageVal) + 1 + len(header2) + len(indexVal) + 1)
	p := &packFile{data: data, index: make(map[string][2]int64), base: base}
	for _, line := range bytes.Split(indexVal, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		parts := bytes.Split(line, []byte("\t"))
		if len(parts) != 3 {
			return nil, fmt.Errorf("bad index line")
		}
		off, err := strconv.ParseInt(string(parts[1]), 10, 64)
		if err != nil {
			return nil, err
		}
		size, err := strconv.ParseInt(string(parts[2]), 10, 64)
		if err != nil {
			return nil, err
		}
		p.index[string(parts[0])] = [2]int64{off, size}
	}
	return p, nil
}

func (p *packFile) record(key string) ([]byte, error) {
	loc, ok := p.index[key]
	if !ok {
		return nil, fmt.Errorf("missing record %q", key)
	}
	start := p.base + loc[0]
	return p.data[start : start+loc[1]], nil
}

func fieldsOf(rec []byte) ([][2]string, error) {
	// Returns name -> hex/string representation? We need raw bytes for file/text; return pairs name, value as string (non-binary headers/options/paths) or special raw.
	var out [][2]string
	r := bufio.NewReader(bytes.NewReader(rec))
	for {
		name, n, err := readFieldHeader(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		nl, err := r.ReadByte()
		if err != nil || nl != '\n' {
			return nil, fmt.Errorf("bad field newline")
		}
		out = append(out, [2]string{name, string(buf)})
	}
	return out, nil
}

func scriptKindForPath(path string) core.ScriptKind {
	switch {
	case strings.HasSuffix(path, ".tsx"):
		return core.ScriptKindTSX
	case strings.HasSuffix(path, ".jsx"):
		return core.ScriptKindJSX
	case strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".mjs") || strings.HasSuffix(path, ".cjs"):
		return core.ScriptKindJS
	case strings.HasSuffix(path, ".json"):
		return core.ScriptKindJSON
	default:
		return core.ScriptKindTS
	}
}

func extractImports(path string, text []byte, cs tspath.CaseSensitivity) []ImportCase {
	sk := scriptKindForPath(path)
	if sk == core.ScriptKindJSON {
		return nil
	}
	parseOpts := ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(path),
		PathKey:  cs.PathKey(tspath.RootedPath(path)),
	}
	sf := parser.ParseSourceFile(parseOpts, string(text), sk)
	if sf == nil {
		return nil
	}
	var out []ImportCase
	for _, imp := range sf.Imports() {
		out = append(out, ImportCase{Text: imp.Text()})
	}
	return out
}

func genpack(packPath, outPath string) error {
	p, err := openPack(packPath)
	if err != nil {
		return err
	}
	fileCache := make(map[string]struct {
		path string
		text []byte
	})
	getFile := func(hash string) (string, []byte, error) {
		if f, ok := fileCache[hash]; ok {
			return f.path, f.text, nil
		}
		rec, err := p.record("file " + hash)
		if err != nil {
			return "", nil, err
		}
		fs, err := fieldsOf(rec)
		if err != nil {
			return "", nil, err
		}
		var path string
		var text []byte
		for _, kv := range fs {
			if kv[0] == "path" {
				path = kv[1]
			} else if kv[0] == "text" {
				text = []byte(kv[1])
			}
		}
		if path == "" {
			return "", nil, fmt.Errorf("file record without path")
		}
		fileCache[hash] = struct {
			path string
			text []byte
		}{path, text}
		return path, text, nil
	}
	// keys are sorted by bytes in pack index; iterate data map in deterministic sorted order.
	keys := make([]string, 0)
	for k := range p.index {
		if strings.HasPrefix(k, "case ") {
			keys = append(keys, k)
		}
	}
	// sort keys
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer out.Close()
	bw := bufio.NewWriterSize(out, 1024*1024)
	defer bw.Flush()
	id := 0
	for _, key := range keys {
		rec, err := p.record(key)
		if err != nil {
			return err
		}
		fs, err := fieldsOf(rec)
		if err != nil {
			return err
		}
		var fileHashes []string
		var optsJSON []byte
		var base, cwd string
		cs := true
		var symlinks map[string]string
		var roots []string
		for _, kv := range fs {
			switch kv[0] {
			case "file":
				fileHashes = append(fileHashes, kv[1])
			case "options":
				optsJSON = []byte(kv[1])
			case "base":
				base = kv[1]
			case "cwd":
				cwd = kv[1]
			case "caseSensitive":
				cs = kv[1] == "true"
			case "symlinks":
				_ = json.Unmarshal([]byte(kv[1]), &symlinks)
			case "roots":
				_ = json.Unmarshal([]byte(kv[1]), &roots)
			}
		}
		if len(fileHashes) <= 1 {
			continue
		}
		fileCases := make([]FileCase, 0, len(fileHashes))
		hasNodeModules := false
		for _, h := range fileHashes {
			path, text, err := getFile(h)
			if err != nil {
				return err
			}
			if strings.Contains(path, "/node_modules/") {
				hasNodeModules = true
			}
			isJS := strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".jsx") ||
				strings.HasSuffix(path, ".mjs") || strings.HasSuffix(path, ".cjs")
			rawCS := tspath.CaseSensitive
			if !cs {
				rawCS = tspath.CaseInsensitive
			}
			imports := extractImports(path, text, rawCS)
			fileCases = append(fileCases, FileCase{
				Path:    path,
				TextHex: hex.EncodeToString(text),
				Imports: imports,
				IsJS:    isJS,
			})
		}
		if !hasNodeModules {
			continue
		}
		var goOpts core.CompilerOptions
		if len(optsJSON) > 0 {
			if err := ijson.Unmarshal(optsJSON, &goOpts); err != nil {
				return fmt.Errorf("pack options %s: %w", key, err)
			}
		}
		if base == "" {
			base = cwd
		}
		if cwd == "" {
			cwd = base
		}
		// common source directory: approximate with base directory.
		common := base
		var sl []SymlinkCase
		for link, target := range symlinks {
			sl = append(sl, SymlinkCase{Link: link, Target: target})
		}
		// sort symlinks for determinism
		for i := 1; i < len(sl); i++ {
			for j := i; j > 0 && sl[j].Link < sl[j-1].Link; j-- {
				sl[j], sl[j-1] = sl[j-1], sl[j]
			}
		}
		pairs := make([]PairCase, 0, len(fileCases)*len(fileCases))
		for _, imp := range fileCases {
			for _, tgt := range fileCases {
				pairs = append(pairs, PairCase{
					Importing:    imp.Path,
					Target:       tgt.Path,
					RelativePref: 0,
					EndingPref:   0,
					OverrideMode: 0,
				})
			}
		}
		c := Case{
			ID:            id,
			Base:          cwd,
			CommonSource:  common,
			CaseSensitive: cs,
			Files:         fileCases,
			Symlinks:      sl,
			Options:       optionsToCase(&goOpts),
			Pairs:         pairs,
		}
		enc, err := json.Marshal(c)
		if err != nil {
			return err
		}
		bw.Write(enc)
		bw.WriteByte('\n')
		id++
	}
	fmt.Fprintf(os.Stderr, "genpack: %d cases\n", id)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: specifiers_oracle run CASES | genpack PACK OUT")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: specifiers_oracle run CASES")
			os.Exit(2)
		}
		err = run(os.Args[2])
	case "genpack":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: specifiers_oracle genpack PACK OUT")
			os.Exit(2)
		}
		err = genpack(os.Args[2], os.Args[3])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
