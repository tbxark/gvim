package syntax

import (
	"cmp"
	"strings"

	"ekesti.dev/limn"
	"ekesti.dev/limn/lang"
)

// Lexer binds a limn grammar to the name used by the editor and plugins.
type Lexer struct {
	grammar *limn.Grammar
	name    string
}

// Name returns the editor's language name, or "fallback" for an unknown language.
func (l *Lexer) Name() string {
	if l == nil || l.grammar == nil {
		return "fallback"
	}
	return l.name
}

var registry = lang.All()
var fallback = &Lexer{}

// Keep editor language names stable even when limn uses a short extension as
// the grammar ID. These names also appear in sessions and language settings.
var displayNames = map[string]string{
	"abap": "ABAP", "ada": "Ada", "ahk": "AutoHotkey", "angular": "Angular", "antlr": "ANTLR",
	"apache": "Apache", "apex": "Apex", "applescript": "AppleScript", "arkts": "ArkTS", "asciidoc": "AsciiDoc",
	"asl": "ASL", "asm": "Assembly", "astro": "Astro", "awk": "Awk", "bash": "Bash", "bat": "Batchfile",
	"beancount": "Beancount", "bibtex": "BibTeX", "bicep": "Bicep", "blade": "Blade", "c": "C", "c3": "C3",
	"caddy": "Caddyfile", "cairo": "Cairo", "cangjie": "Cangjie", "clojure": "Clojure", "cmake": "CMake",
	"cobol": "COBOL", "codeowners": "CODEOWNERS", "codeql": "CodeQL", "coffee": "CoffeeScript", "coq": "Coq",
	"cpp": "C++", "crystal": "Crystal", "cs": "C#", "css": "CSS", "csv": "CSV", "cue": "CUE", "cypher": "Cypher",
	"d": "D", "dart": "Dart", "diff": "Diff", "docker": "Docker", "dts": "DTS", "elixir": "Elixir", "elm": "Elm",
	"erb": "ERB", "erlang": "Erlang", "fish": "Fish", "fortran": "Fortran", "fsharp": "F#", "gdscript": "GDScript",
	"gdshader": "GDShader", "gherkin": "Gherkin", "gleam": "Gleam", "glsl": "GLSL", "gn": "GN", "go": "Go",
	"graphql": "GraphQL", "groovy": "Groovy", "hack": "Hack", "haml": "Haml", "handlebars": "Handlebars",
	"haskell": "Haskell", "haxe": "Haxe", "hcl": "HCL", "hlsl": "HLSL", "html": "HTML", "http": "HTTP",
	"hurl": "Hurl", "ini": "INI", "jai": "Jai", "java": "Java", "jinja": "Jinja", "js": "JavaScript", "json": "JSON",
	"jsonnet": "Jsonnet", "jsx": "JSX", "julia": "Julia", "just": "Justfile", "kdl": "KDL", "kt": "Kotlin", "kusto": "Kusto",
	"lean": "Lean", "liquid": "Liquid", "lisp": "Common Lisp", "llvm": "LLVM", "lua": "Lua", "luau": "Luau",
	"make": "Makefile", "matlab": "MATLAB", "md": "markdown", "mdx": "MDX", "mermaid": "Mermaid", "meson": "Meson",
	"mojo": "Mojo", "moonbit": "MoonBit", "move": "Move", "nginx": "Nginx", "nim": "Nim", "nix": "Nix", "nu": "Nu",
	"nunjucks": "Nunjucks", "objc": "Objective-C", "objcpp": "Objective-C++", "ocaml": "OCaml", "odin": "Odin",
	"openscad": "OpenSCAD", "org": "Org", "pascal": "Pascal", "perl": "Perl", "php": "PHP", "pkl": "Pkl", "plain": "plaintext",
	"po": "Gettext", "powershell": "PowerShell", "prisma": "Prisma", "prolog": "Prolog", "proto": "Protocol Buffer",
	"pug": "Pug", "puppet": "Puppet", "purescript": "PureScript", "py": "Python", "qml": "QML", "r": "R",
	"raku": "Raku", "razor": "Razor", "rb": "Ruby", "regex": "Regex", "ron": "RON", "rs": "Rust", "rst": "reStructuredText",
	"sass": "Sass", "scala": "Scala", "scheme": "Scheme", "scss": "SCSS", "shaderlab": "ShaderLab", "smithy": "Smithy",
	"solidity": "Solidity", "sparql": "SPARQL", "sql": "SQL", "stylus": "Stylus", "surrealql": "SurrealQL",
	"svelte": "Svelte", "svg": "SVG", "swift": "Swift", "tcl": "Tcl", "tex": "TeX", "thrift": "Thrift",
	"toml": "TOML", "ts": "TypeScript", "tsv": "TSV", "tsx": "TSX", "turtle": "Turtle", "twig": "Twig",
	"typespec": "TypeSpec", "typst": "Typst", "v": "V", "vala": "Vala", "vb": "VB", "verilog": "Verilog",
	"vhdl": "VHDL", "vim": "Vim", "vue": "Vue", "vyper": "Vyper", "wat": "WAT", "wgsl": "WGSL", "wikitext": "Wikitext",
	"wit": "WIT", "wolfram": "Wolfram", "wxml": "WXML", "xml": "XML", "yaml": "YAML", "zig": "Zig",
}

var lexers = buildLexers()

func buildLexers() map[string]*Lexer {
	out := make(map[string]*Lexer)
	for _, id := range registry.Names() {
		g := registry.Lookup(id)
		l := &Lexer{grammar: g, name: cmp.Or(displayNames[id], id)}
		out[id] = l
		out[strings.ToLower(l.name)] = l
		for _, alias := range g.Aliases() {
			out[strings.ToLower(alias)] = l
		}
	}
	return out
}

// LexerByName accepts a display name, grammar ID or alias, including plaintext.
// It returns nil for an unknown name.
func LexerByName(name string) *Lexer {
	if len(name) > maxLanguageName {
		return nil
	}
	return lexers[strings.ToLower(strings.TrimSpace(name))]
}

// GrammarNames returns the registered grammar names and aliases for the CLI.
func GrammarNames() []string {
	names := make([]string, 0, len(lexers))
	for n := range lexers {
		names = append(names, n)
	}
	return names
}
