package syntax

import (
	"path/filepath"
	"strings"
)

// limn registers language names and aliases but only its CLI matches paths.
// Check special basenames before extensions, including files such as CMakeLists.txt.
var filenames = map[string]string{
	".htaccess": "apache", "httpd.conf": "apache", "apache2.conf": "apache", "caddyfile": "caddy",
	"cmakelists.txt": "cmake", "codeowners": "codeowners", "dockerfile": "docker", "containerfile": "docker",
	"commit_editmsg": "git-commit", "merge_msg": "git-commit", "squash_msg": "git-commit", "tag_editmsg": "git-commit",
	"git-rebase-todo": "git-rebase", "jenkinsfile": "groovy", "justfile": "just", "makefile": "make", "gnumakefile": "make",
	"meson.build": "meson", "meson.options": "meson", "meson_options.txt": "meson", "BUILD": "py", "WORKSPACE": "py",
	"ssh_config": "ssh-config", "sshd_config": "ssh-config", "_vimrc": "vim", "vimrc": "vim", ".gvimrc": "vim",
	".bashrc": "bash", ".bash_profile": "bash", ".profile": "bash", ".zshrc": "bash", ".zprofile": "bash",
	"nginx.conf": "nginx", "gemfile": "rb", "rakefile": "rb", "vagrantfile": "rb", "podfile": "rb",
}

// Extensions that differ from the grammar ID and its aliases.
var extensions = map[string]string{
	"ah2": "ahk", "trigger": "apex", "scpt": "applescript", "asc": "asciidoc", "bean": "beancount",
	"bicepparam": "bicep", "c3i": "c3", "c3t": "c3", "cbl": "cobol", "cpy": "cobol", "qll": "codeql",
	"cson": "coffee", "cake": "coffee", "di": "d", "escript": "erlang", "f08": "fortran", "f": "fortran", "for": "fortran",
	"gdshaderinc": "gdshader", "feature": "gherkin", "gni": "gn", "hhi": "hack", "lhs": "haskell", "fxh": "hlsl",
	"service": "ini", "timer": "ini", "socket": "ini", "lsp": "lisp", "m": "objc", "mbti": "moonbit", "nims": "nim",
	"nimble": "nim", "pp": "pascal", "inc": "pascal", "t": "perl", "epp": "puppet", "rakumod": "raku", "rakutest": "raku",
	"pm6": "raku", "pl6": "raku", "rest": "rst", "ss": "scheme", "tk": "tcl", "vsh": "v", "bas": "vb", "cls": "vb",
	"v": "verilog", "vh": "verilog", "svh": "verilog", "wls": "wolfram", "pyi": "py", "pyw": "py", "mdown": "md",
	"mkd": "md", "mdwn": "md", "gradle": "groovy", "gemspec": "rb", "rake": "rb", "bashrc": "bash", "zshrc": "bash",
}

func filenameLexer(filename string) *Lexer {
	base := filepath.Base(filename)
	if id := filenames[base]; id != "" {
		return lexers[id]
	}
	base = strings.ToLower(base)
	if id := filenames[base]; id != "" {
		return lexers[id]
	}
	switch {
	case strings.HasPrefix(base, "dockerfile."), strings.HasPrefix(base, "containerfile."):
		return lexers["docker"]
	case strings.HasPrefix(base, ".env."):
		return lexers["dotenv"]
	case strings.HasSuffix(base, ".blade.php"):
		return lexers["blade"]
	case strings.HasSuffix(base, ".component.html"):
		return lexers["angular"]
	}
	ext := strings.TrimPrefix(filepath.Ext(base), ".")
	if id := extensions[ext]; id != "" {
		return lexers[id]
	}
	return lexers[ext]
}
