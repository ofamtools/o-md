package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestNoGodFiles(t *testing.T) {
	for path := range sourceFiles(t, ".") {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Count(b, []byte{'\n'}) >= 1000 {
			t.Errorf("%s reaches 1000 lines", path)
		}
	}
}
func TestSubsystemLayout(t *testing.T) {
	peers := map[string]bool{}
	for path, file := range sourceFiles(t, "subsystems") {
		parts := strings.Split(path, "/")
		if len(parts) != 3 {
			t.Errorf("nested subsystem %s", path)
		}
		if parts[1] != "values" {
			peers[parts[1]] = true
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && strings.Contains(id.Name, "Facade") {
				t.Errorf("%s: forbidden Facade name %s", path, id.Name)
			}
			return true
		})
	}
	for peer := range peers {
		if _, err := os.Stat(filepath.Join("subsystems", peer, peer+".go")); err != nil {
			t.Errorf("%s needs its subsystem entry: %v", peer, err)
		}
	}
}
func TestDomainFilenames(t *testing.T) {
	for path := range sourceFiles(t, ".") {
		name := strings.ToLower(filepath.Base(path))
		for _, prefix := range []string{"wave", "sprint", "phase", "milestone"} {
			if strings.HasPrefix(name, prefix) {
				t.Errorf("%s needs a domain filename", path)
			}
		}
	}
}
func complexity(body *ast.BlockStmt) int {
	score := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			score++
		case *ast.CaseClause:
			if n.List != nil {
				score++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				score++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				score++
			}
		case *ast.FuncLit:
			return false
		}
		return true
	})
	return score
}
func TestSubsystemsMaxComplexity(t *testing.T) {
	for path, file := range sourceFiles(t, "subsystems") {
		ast.Inspect(file, func(n ast.Node) bool {
			switch f := n.(type) {
			case *ast.FuncDecl:
				if f.Body != nil && complexity(f.Body) > 12 {
					t.Errorf("%s %s complexity %d > 12", path, f.Name, complexity(f.Body))
				}
			case *ast.FuncLit:
				if complexity(f.Body) > 12 {
					t.Errorf("%s closure complexity %d > 12", path, complexity(f.Body))
				}
			}
			return true
		})
	}
}
func receiverName(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.StarExpr:
		return receiverName(x.X)
	case *ast.IndexExpr:
		return receiverName(x.X)
	case *ast.IndexListExpr:
		return receiverName(x.X)
	}
	return ""
}

// Descriptors are flat input records with no receiver behavior. Aggregates and
// results own behavior; every such type must keep all of its fields private.
func aggregateViolations(files map[string]*ast.File) []string {
	methods := map[string]bool{}
	inputs := map[string]bool{}
	results := map[string]bool{}
	for path, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			prefix := filepath.Dir(path) + "/"
			if fn.Recv != nil {
				methods[prefix+receiverName(fn.Recv.List[0].Type)] = true
			}
			if fn.Type.Params != nil {
				for _, field := range fn.Type.Params.List {
					inputs[prefix+receiverName(field.Type)] = true
				}
			}
			if fn.Type.Results != nil {
				for _, field := range fn.Type.Results.List {
					results[prefix+receiverName(field.Type)] = true
				}
			}
		}
	}
	for key := range results {
		if !inputs[key] {
			methods[key] = true
		}
	}

	var errors []string
	for path, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			record, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			if !methods[filepath.Dir(path)+"/"+spec.Name.Name] {
				return true
			}
			for _, field := range record.Fields.List {
				if len(field.Names) == 0 {
					name := receiverName(field.Type)
					if name != "" && ast.IsExported(name) {
						errors = append(errors, path+": embedded "+spec.Name.Name+"."+name)
					}
				}
				for _, name := range field.Names {
					if name.IsExported() {
						errors = append(errors, path+": "+spec.Name.Name+"."+name.Name)
					}
				}
			}
			return true
		})
	}
	return errors
}
func TestStatefulAggregatesEncapsulated(t *testing.T) {
	for _, err := range aggregateViolations(sourceFiles(t, "subsystems")) {
		t.Error(err)
	}
}
func TestEntryPointPurity(t *testing.T) {
	files := sourceFiles(t, "subsystems")
	entries := map[string]string{}
	counts := map[string]int{}
	for path, file := range files {
		peer := filepath.Base(filepath.Dir(path))
		if filepath.Base(path) != peer+".go" {
			continue
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				typ, ok := spec.(*ast.TypeSpec)
				if ok && typ.Name.IsExported() {
					entries[filepath.Dir(path)] = typ.Name.Name
				}
			}
		}
	}
	for path, file := range files {
		entry := entries[filepath.Dir(path)]
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() || receiverName(fn.Recv.List[0].Type) != entry {
				continue
			}
			counts[filepath.Dir(path)]++
			if fn.Body == nil || len(fn.Body.List) != 1 {
				t.Errorf("%s.%s must be one delegation", path, fn.Name)
			}
		}
	}
	for path := range entries {
		if counts[path] < 1 || counts[path] > 3 {
			t.Errorf("%s has %d entry lifecycle methods across package", path, counts[path])
		}
	}
}
func TestEnginesSealed(t *testing.T) {
	for path, file := range sourceFiles(t, "subsystems") {
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok && strings.HasSuffix(spec.Name.Name, "Engine") && spec.Name.IsExported() {
				t.Errorf("%s: exported engine %s", path, spec.Name)
			}
			return true
		})
	}
}

// Local type-checking recovers selector ownership even when external types are
// unavailable. Compilation is checked separately; this guard uses types.Var
// identity, so renaming fields cannot bypass it.
type localImporter struct {
	packages map[string]*types.Package
	files    map[string][]*ast.File
	fset     *token.FileSet
	infos    map[string]*types.Info
}

func (i *localImporter) Import(path string) (*types.Package, error) {
	if p := i.packages[path]; p != nil {
		return p, nil
	}
	if files := i.files[path]; files != nil {
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
		cfg := types.Config{Importer: i, Error: func(error) {}}
		p, _ := cfg.Check(path, i.fset, files, info)
		if p != nil {
			i.packages[path] = p
			i.infos[path] = info
			return p, nil
		}
	}
	p := types.NewPackage(path, filepath.Base(path))
	p.MarkComplete()
	i.packages[path] = p
	return p, nil
}
func namedType(t types.Type) *types.Named {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, _ := t.(*types.Named)
	return n
}
func crossTypeViolations(files []*ast.File, info *types.Info) []string {
	owners := map[*types.Var]*types.Named{}
	descriptors := map[*types.Named]bool{}
	for _, object := range info.Defs {
		tn, ok := object.(*types.TypeName)
		if !ok {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		record, ok := named.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		descriptors[named] = named.NumMethods() == 0
		for n := 0; n < record.NumFields(); n++ {
			owners[record.Field(n)] = named
		}
	}
	var violations []string
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var receiver *types.Named
			if fn.Recv != nil {
				receiver = namedType(info.Types[fn.Recv.List[0].Type].Type)
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				selector, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				sel := info.Selections[selector]
				if sel == nil || sel.Kind() != types.FieldVal {
					return true
				}
				field, ok := sel.Obj().(*types.Var)
				if !ok {
					return true
				}
				owner := owners[field]
				if owner == nil {
					owner = namedType(sel.Recv())
					if owner != nil && (owner.Obj().Pkg() == nil || !strings.HasPrefix(owner.Obj().Pkg().Path(), "ofam.dev/o-md/")) {
						owner = nil
					}
				}
				if owner == nil || descriptors[owner] || owner.NumMethods() == 0 || (receiver != nil && owner.Origin() == receiver.Origin()) {
					return true
				}
				violations = append(violations, fmt.Sprintf("%s accesses %s.%s", fn.Name, owner.Obj().Name(), field.Name()))
				return true
			})
		}
	}
	return violations
}
func TestNoCrossTypeFieldAccess(t *testing.T) {
	i := &localImporter{packages: map[string]*types.Package{}, files: map[string][]*ast.File{}, fset: token.NewFileSet(), infos: map[string]*types.Info{}}
	for path := range sourceFiles(t, "subsystems") {
		f, err := parser.ParseFile(i.fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		pkg := "ofam.dev/o-md/" + filepath.ToSlash(filepath.Dir(path))
		i.files[pkg] = append(i.files[pkg], f)
	}
	for pkg, files := range i.files {
		if _, err := i.Import(pkg); err != nil {
			t.Fatal(err)
		}
		for _, v := range crossTypeViolations(files, i.infos[pkg]) {
			t.Errorf("%s: %s", pkg, v)
		}
	}
}
func TestEncapsulationGuardsRejectRenamedState(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "fixture.go", `package fixture; type Box struct { Renamed int };func(b *Box)Value()int{return b.Renamed};type Reader struct{};func(Reader)Read(b *Box)int{return b.Renamed}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*ast.File{"fixture.go": f}
	if len(aggregateViolations(files)) != 1 {
		t.Fatal("export guard missed renamed state")
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := new(types.Config).Check("fixture", fset, []*ast.File{f}, info); err != nil {
		t.Fatal(err)
	}
	if len(crossTypeViolations([]*ast.File{f}, info)) != 1 {
		t.Fatal("ownership guard missed cross-type state")
	}
}
func TestNoHiding(t *testing.T) {
	forbidden := map[string]bool{"ReadOnly": true, "FormHidden": true, "Hidden": true, "InternalOnly": true}
	for path, file := range sourceFiles(t, ".") {
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if ok && (forbidden[id.Name] || strings.HasPrefix(id.Name, "OmitFrom") || strings.HasPrefix(id.Name, "HideIn") || strings.HasPrefix(id.Name, "SkipIn")) {
				t.Errorf("%s: hidden property %s", path, id.Name)
			}
			return true
		})
	}
}
func TestNoCategoryExclusion(t *testing.T) {
	paths, err := filepath.Glob("subsystems/catalog/data/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err = json.Unmarshal(b, &value); err != nil {
			t.Fatal(err)
		}
		walkJSON(value, func(s string) {
			if strings.Contains(s, "!facts.column") || strings.Contains(s, "!facts.readOnly") {
				t.Errorf("%s: category exclusion %s", path, s)
			}
		})
	}
}
func walkJSON(v any, visit func(string)) {
	switch v := v.(type) {
	case string:
		visit(v)
	case []any:
		for _, item := range v {
			walkJSON(item, visit)
		}
	case map[string]any:
		for _, item := range v {
			walkJSON(item, visit)
		}
	}
}
func TestNoNormalBase(t *testing.T) {
	for _, mode := range catalogValue[[]map[string]any]("modes") {
		if mode["name"] != "normal" && mode["base"] == "normal" {
			t.Errorf("modal mode inherits normal: %v", mode)
		}
	}
}

func TestNoCustomModals(t *testing.T) {
	for path, file := range sourceFiles(t, ".") {
		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "/modal\"") {
				t.Errorf("%s imports custom modal API", path)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok && strings.HasSuffix(spec.Name.Name, "Modal") && path != "subsystems/rendering/modal.go" {
				t.Errorf("%s declares custom modal %s", path, spec.Name)
			}
			return true
		})
	}
}
func TestNoColourLiterals(t *testing.T) {
	for path, file := range sourceFiles(t, "subsystems") {
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, word := range strings.Fields(value) {
				if colourLiteral.MatchString(word) {
					t.Errorf("%s embeds colour %s outside theme data", path, word)
				}
			}
			return true
		})
	}
}

var colourLiteral = regexp.MustCompile(`^#[[:xdigit:]]{3}([[:xdigit:]]{3})?$`)

func TestNoCodeDefined(t *testing.T) {
	for path, file := range sourceFiles(t, ".") {
		if strings.HasPrefix(path, "ext/") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			literal, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			array, ok := literal.Type.(*ast.ArrayType)
			if !ok || len(literal.Elts) == 0 {
				return true
			}
			selector, ok := array.Elt.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok {
				return true
			}
			if pkg.Name == "core" && (selector.Sel.Name == "Binding" || selector.Sel.Name == "Mode" || selector.Sel.Name == "ParamSpec") {
				t.Errorf("%s compiles %s instances; load JSON data", path, selector.Sel.Name)
			}
			return true
		})
	}
}
func TestActionCatalog(t *testing.T) {
	commands := map[string]bool{}
	for _, spec := range commandSpecs() {
		commands[spec.ID] = true
	}
	for _, binding := range defaultBindings() {
		id := binding.Command
		if id == "" || strings.HasPrefix(id, "motion.") || strings.HasPrefix(id, "input.") {
			continue
		}
		if !commands[id] {
			t.Errorf("binding targets undeclared action %s", id)
		}
	}
	for _, definition := range cliDefinitions {
		if subcommands[definition.Name].run == nil {
			t.Errorf("CLI catalog action %s has no atom", definition.Action)
		}
	}
}

func TestReservedPageKeys(t *testing.T) {
	for _, binding := range defaultBindings() {
		for _, k := range binding.Keys {
			if (k == "[" || k == "]") && binding.Command != "page.prev" && binding.Command != "page.next" {
				t.Errorf("reserved page key %v bound to %s", binding.Keys, binding.Command)
			}
		}
	}
}

func TestBehavioralInvariants(t *testing.T) {
	st, root := testStore(t)
	row, err := st.Create("invariant", root, nil)
	if err != nil {
		t.Fatal(err)
	}
	env := newEnv(st, Config{Cwd: root})
	sh := newShell(env, "")
	d := newDriver(sh, 120, 32)

	// 1. Single active focus + paired-location sync + zero mutation during View().
	before := appOf(sh.State)
	v1 := sh.View().Content
	v2 := sh.View().Content
	after := appOf(sh.State)
	if v1 != v2 || before.Focus != after.Focus || before.ReaderPath != after.ReaderPath || before.Pair != after.Pair {
		t.Fatal("View() mutated application state or produced non-deterministic frame")
	}
	if after.Focus != nodeList || after.Pair.Location() != row.Path || after.Pair.Focus() != nodeList {
		t.Fatalf("paired location out of sync on list focus: focus=%s pair=%+v", after.Focus, after.Pair)
	}
	d.keys("enter")
	if a := appOf(sh.State); a.Focus != nodeReader || a.Pair.Location() != row.Path || a.Pair.Focus() != nodeReader {
		t.Fatalf("paired location out of sync on reader focus: focus=%s pair=%+v", a.Focus, a.Pair)
	}
	d.keys("esc")

	// 2. Overlay focus trap & binding isolation: opening properties modal traps focus and ignores normal-mode keys.
	d.keys("g", "p")
	if len(sh.State.Modals) != 1 || sh.State.Modals[0].ID != modalForm {
		t.Fatalf("expected properties modal, got %+v", sh.State.Modals)
	}
	modalNode := env.view(sh.State)
	if len(modalNode.Children) < 2 || modalNode.Children[1].Kind != "overlay" {
		t.Fatalf("modal must render as KindOverlay, got %+v", modalNode.Children)
	}
	// Every property on the record is present in the universal form without hidden/read-only exclusions.
	props, err := st.Properties(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	fd, ok := modalData(sh.State, modalForm).(docFormData)
	if !ok || fd.M == nil {
		t.Fatal("properties modal missing form model")
	}
	seen := map[string]bool{}
	for _, spec := range fd.M.Specs {
		seen[spec.Name] = true
	}
	for k := range props {
		if !seen[k] {
			t.Errorf("property %q omitted from universal form", k)
		}
	}
	// Normal-mode focus toggle ('tab' moves form fields, 'q' types into field, never quits).
	d.keys("q")
	if len(sh.State.Modals) != 1 {
		t.Fatal("normal-mode key leaked through modal isolation")
	}
	d.keys("esc")
	if len(sh.State.Modals) != 0 {
		t.Fatal("esc did not close modal")
	}
}
