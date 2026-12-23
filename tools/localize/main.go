// Command localize 将目录查找应用于原生 UI 展示字面量。模型值、内部路由标识符
// 和弹窗判别值保持不变。
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "catalogs" {
		updateCatalogs()
		return
	}
	err := filepath.WalkDir("internal/ui", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") || entry.Name() == "language.go" {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		const widgetPath = "github.com/sbgayhub/vray/internal/ui/widget"
		inWidget := file.Name.Name == "widget"
		needsImport := !inWidget
		for _, spec := range file.Imports {
			if spec.Path.Value == strconv.Quote(widgetPath) {
				needsImport = false
			}
		}
		changed := false
		translate := func(value ast.Expr) ast.Expr {
			changed = true
			var target ast.Expr = ast.NewIdent("Tr")
			if !inWidget {
				target = &ast.SelectorExpr{X: ast.NewIdent("widget"), Sel: ast.NewIdent("Tr")}
			}
			return &ast.CallExpr{Fun: target, Args: []ast.Expr{ast.NewIdent("c"), value}}
		}
		wrap := func(value ast.Expr) ast.Expr {
			lit, ok := value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return value
			}
			text, _ := strconv.Unquote(lit.Value)
			if !strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				return value
			}
			return translate(lit)
		}
		for _, declaration := range file.Decls {
			fn, ok := declaration.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			hasContext := false
			for _, param := range fn.Type.Params.List {
				for _, name := range param.Names {
					if name.Name == "c" {
						hasContext = true
					}
				}
			}
			if !hasContext {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if selectCall, ok := n.Fun.(*ast.SelectorExpr); ok {
						switch selectCall.Sel.Name {
						case "Checkbox", "Switch":
							if receiver, ok := selectCall.X.(*ast.Ident); ok && receiver.Name == "ui" && len(n.Args) == 3 {
								n.Args[2] = wrap(n.Args[2])
							}
						case "Text":
							if receiver, ok := selectCall.X.(*ast.Ident); ok && receiver.Name == "ui" && len(n.Args) == 2 {
								n.Args[1] = wrap(n.Args[1])
								if value, ok := n.Args[1].(*ast.Ident); ok {
									selected := map[string]bool{"title": true, "label": true, "hint": true, "status": true, "expiry": true, "state": true, "peakText": true}
									if selected[value.Name] || (value.Name == "value" && fn.Name.Name != "InfoPair") {
										n.Args[1] = translate(value)
									}
								}
							}
						case "FieldGroup":
							if len(n.Args) > 1 {
								n.Args[1] = wrap(n.Args[1])
							}
						case "Sprintf", "Placeholder", "Tooltip":
							if len(n.Args) > 0 {
								n.Args[0] = wrap(n.Args[0])
							}
						}
					}
				case *ast.KeyValueExpr:
					if key, ok := n.Key.(*ast.Ident); ok && (key.Name == "Help" || key.Name == "Placeholder") {
						n.Value = wrap(n.Value)
					}
				}
				return true
			})
		}
		if changed {
			if needsImport {
				spec := &ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(widgetPath)}}
				decl := &ast.GenDecl{Tok: token.IMPORT, Specs: []ast.Spec{spec}}
				file.Decls = append([]ast.Decl{decl}, file.Decls...)
			}
			var out bytes.Buffer
			if err := format.Node(&out, fset, file); err != nil {
				return err
			}
			if err := os.WriteFile(path, out.Bytes(), 0644); err != nil {
				return err
			}
			fmt.Println(path)
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
}
