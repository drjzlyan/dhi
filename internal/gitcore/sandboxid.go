package gitcore

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// WriteSandboxConfig writes the git config an agent's git reads as its
// global one where ~/.gitconfig is not in the sandbox (bubblewrap, F-205).
// It holds the user's name and email and nothing else: no credential
// helper, token or alias crosses. As the global level, a repo's own
// identity still wins. A member whose folder gets another identity through
// the user's includeIf keeps it. "" and no file when no identity is set:
// git then says so itself.
func WriteSandboxConfig(ctx context.Context, r *Runner, path string, repos []string) (string, error) {
	get := func(dir string) Identity {
		read := func(key string) string {
			out, _, err := r.Run(ctx, dir, "config", "--get", key)
			if err != nil {
				return ""
			}
			return strings.TrimSpace(out)
		}
		return Identity{Name: read("user.name"), Email: read("user.email")}
	}
	// "/" is in no repo, so this is the identity outside any project. All
	// levels count (--global would miss ~/.config/git/config).
	base := get("/")
	files := map[string]string{}
	var body strings.Builder
	body.WriteString("# Written by DHI for agents in the sandbox: your git name and email only.\n")
	body.WriteString(userSection(base))
	repos = append([]string(nil), repos...)
	sort.Slice(repos, func(i, j int) bool { return len(repos[i]) < len(repos[j]) }) // the inner repo wins
	for i, repo := range repos {
		id := get(repo)
		if id == base || id == (Identity{}) {
			continue
		}
		if real, err := filepath.EvalSymlinks(repo); err == nil {
			repo = real
		}
		part := path + "-" + strconv.Itoa(i)
		files[part] = userSection(id)
		body.WriteString("[includeIf " + configQuote("gitdir:"+globEscape(repo)+"/") + "]\n\tpath = " + configQuote(part) + "\n")
	}
	if base == (Identity{}) && len(files) == 0 {
		return "", nil
	}
	files[path] = body.String()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	for p, text := range files {
		if err := replaceFile(p, text); err != nil {
			return "", err
		}
	}
	return path, nil
}

// replaceFile writes text to p in one step, so a run starting meanwhile
// never reads half a file; an unchanged file is left alone.
func replaceFile(p, text string) error {
	if old, err := os.ReadFile(p); err == nil && string(old) == text {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".gitconfig-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func userSection(id Identity) string {
	out := ""
	if id.Name != "" {
		out += "\tname = " + configQuote(id.Name) + "\n"
	}
	if id.Email != "" {
		out += "\temail = " + configQuote(id.Email) + "\n"
	}
	if out == "" {
		return ""
	}
	return "[user]\n" + out
}

// configQuote quotes a git config value or subsection name.
func configQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ").Replace(s) + `"`
}

// globEscape keeps a path literal in a gitdir pattern.
func globEscape(p string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(p)
}
