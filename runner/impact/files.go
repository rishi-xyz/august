package impact

import (
	"path"
	"regexp"
	"strings"
)

// kind is what a changed file means for the flows.
type kind int

// Kinds.
const (
	// source is code or an asset: it affects the flows whose coverage
	// lists it.
	source kind = iota
	// inert never changes what the app does in a browser: docs, tests,
	// editor and CI settings.
	inert
	// global can change every flow: dependencies, build and runtime
	// config, the database schema, files a framework loads by convention.
	global
)

// globalNames are files, by name anywhere in the tree, that can change the
// whole app. Patterns use path.Match.
var globalNames = []string{
	// Dependencies and toolchains.
	"package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "package-lock.json", "npm-shrinkwrap.json",
	"bun.lock", "bun.lockb", ".npmrc", ".yarnrc", ".yarnrc.yml", ".nvmrc", ".node-version", ".tool-versions",
	"go.mod", "go.sum", "go.work", "go.work.sum",
	"requirements*.txt", "Pipfile", "Pipfile.lock", "pyproject.toml", "poetry.lock", "uv.lock", "setup.py", "setup.cfg",
	".python-version", "Gemfile", "Gemfile.lock", ".ruby-version", "composer.json", "composer.lock", "Cargo.toml", "Cargo.lock",
	// Build, boot and runtime config.
	"Dockerfile", "Dockerfile.*", "*.Dockerfile", "*.dockerfile", ".dockerignore", "docker-compose*.yml", "docker-compose*.yaml",
	"compose*.yml", "compose*.yaml", "august.yml", ".august.yml", "devcontainer.json", ".env", ".env.*", "Procfile", "Makefile",
	"tsconfig*.json", "jsconfig*.json", "babel.config.*", ".babelrc*", ".browserslistrc", ".swcrc",
	"next.config.*", "vite.config.*", "webpack.config.*", "rollup.config.*", "postcss.config.*", "tailwind.config.*",
	"nuxt.config.*", "svelte.config.*", "astro.config.*", "remix.config.*", "angular.json", "nest-cli.json",
	"middleware.*", "instrumentation.*", "settings.py", "urls.py", "wsgi.py", "asgi.py", "manage.py", "config.ru",
	// The database schema and seeds.
	"schema.prisma", "schema.rb", "structure.sql", "seeds.rb", "seed.*", "seeds.*",
}

// globalDirs are directories, by name anywhere in the tree, whose files
// can change the whole app.
var globalDirs = map[string]bool{
	"migrations": true, "migrate": true, "initializers": true, ".devcontainer": true,
}

// inertNames are files, by name anywhere in the tree, that do not run.
var inertNames = []string{
	"*.md", "*.markdown", "*.rst", "*.adoc", "LICENSE*", "LICENCE*", "NOTICE*", "AUTHORS*", "CODEOWNERS",
	".gitignore", ".gitattributes", ".editorconfig", ".mailmap",
	".prettierrc*", ".prettierignore", ".eslintrc*", ".eslintignore", "eslint.config.*", ".stylelintrc*",
	".golangci.yml", ".golangci.yaml", ".rubocop.yml", ".pre-commit-config.yaml",
	"*_test.go", "*.test.*", "*.spec.*", "test_*.py", "*_test.py", "*_spec.rb", "*_test.rb",
	"jest.config.*", "vitest.config.*", "playwright.config.*", "cypress.config.*",
}

// inertDirs are directories, by name anywhere in the tree, of files that
// do not run in the app.
var inertDirs = map[string]bool{
	".github": true, ".gitlab": true, ".circleci": true, ".vscode": true, ".idea": true, ".husky": true,
	"__tests__": true, "__mocks__": true, "__snapshots__": true,
}

// inertTop are top-level directories of tests and docs.
var inertTop = map[string]bool{
	"docs": true, ".docs": true, "test": true, "tests": true, "spec": true, "e2e": true, "cypress": true, "playwright": true,
}

// classify says what a change to the file at p (a path from the
// repository root) means for the flows. Global wins over inert, so
// requirements.txt is a dependency, not a text file.
func classify(p string) kind {
	dirs := strings.Split(path.Dir(p), "/")
	base := path.Base(p)
	if matchAny(globalNames, base) || anyIn(globalDirs, dirs) {
		return global
	}
	if matchAny(inertNames, base) || anyIn(inertDirs, dirs) || inertTop[dirs[0]] {
		return inert
	}
	return source
}

// matchAny reports whether name matches one of patterns.
func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// anyIn reports whether one of dirs is in set.
func anyIn(set map[string]bool, dirs []string) bool {
	for _, d := range dirs {
		if set[d] {
			return true
		}
	}
	return false
}

// Next.js file conventions (app router and pages router).
var (
	// appPage is a page of the app router: app/**/page.tsx and the like.
	appPage = regexp.MustCompile(`(?:^|/)app/((?:[^/]+/)*)page\.(?:tsx|ts|jsx|js|mdx)$`)
	// appSpecial is a file the app router loads for every route below it.
	appSpecial = regexp.MustCompile(`(?:^|/)app/(?:[^/]+/)*(?:layout|template|loading|error|not-found|default|global-error)\.(?:tsx|ts|jsx|js)$`)
	// pagesPage is a page of the pages router, outside pages/api.
	pagesPage = regexp.MustCompile(`(?:^|/)pages/((?:[^/]+/)*[^/]+)\.(?:tsx|ts|jsx|js|mdx)$`)
)

// route is the URL path of a page file by Next.js conventions, with
// dynamic segments as :name, and whether p is one. Route groups "(x)" and
// parallel routes "@x" are not in the URL.
func route(p string) (string, bool) {
	var segs []string
	if m := appPage.FindStringSubmatch(p); m != nil {
		segs = strings.Split(strings.TrimSuffix(m[1], "/"), "/")
	} else if m := pagesPage.FindStringSubmatch(p); m != nil {
		segs = strings.Split(m[1], "/")
		if segs[0] == "api" || strings.HasPrefix(segs[len(segs)-1], "_") {
			return "", false
		}
		if segs[len(segs)-1] == "index" {
			segs = segs[:len(segs)-1]
		}
	} else {
		return "", false
	}
	out := []string{}
	for _, s := range segs {
		switch {
		case s == "", strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")"), strings.HasPrefix(s, "@"):
			continue
		case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"):
			out = append(out, ":"+strings.Trim(s, "[.]"))
		default:
			out = append(out, s)
		}
	}
	return "/" + strings.Join(out, "/"), true
}
