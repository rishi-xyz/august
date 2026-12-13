package detect

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// nodeFrameworks maps a dependency to its usual port, most specific first.
var nodeFrameworks = []struct {
	dep  string
	port int
}{
	{"next", 3000},
	{"nuxt", 3000},
	{"@remix-run/node", 3000},
	{"astro", 4321},
	{"@sveltejs/kit", 5173},
	{"@nestjs/core", 3000},
	{"express", 3000},
	{"fastify", 3000},
	{"vite", 5173},
}

// packageManagers maps a lockfile to its manager, preferred first.
var packageManagers = []struct{ lockfile, pm string }{
	{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"},
}

func (d *detector) node() {
	var pkg packageJSON
	if !parseJSON(d.read("package.json"), &pkg) {
		d.stack("node", 0, "", "package.json (unreadable, so nothing more was detected)")
		return
	}
	pm, lock := d.packageManager()
	port, framework := 0, ""
	for _, f := range nodeFrameworks {
		if pkg.has(f.dep) {
			port, framework = f.port, f.dep
			break
		}
	}
	start := ""
	for _, script := range []string{"start", "dev"} {
		if _, ok := pkg.Scripts[script]; ok {
			start = pm + " run " + script
			break
		}
	}
	evidence := "package.json (" + lock + ")"
	if framework != "" {
		evidence = framework + " in package.json (" + lock + ")"
	}
	d.stack("node", port, start, evidence)
	d.nodeServices(pkg, pm)
}

// packageManager is the Node package manager the lockfile names, and the
// lockfile; npm without one.
func (d *detector) packageManager() (pm, lockfile string) {
	for _, m := range packageManagers {
		if d.exists(m.lockfile) {
			return m.pm, m.lockfile
		}
	}
	return "npm", "no lockfile"
}

var prismaProviderRe = regexp.MustCompile(`provider\s*=\s*"(postgresql|mysql)"`)

func (d *detector) nodeServices(pkg packageJSON, pm string) {
	if pkg.has("prisma") || pkg.has("@prisma/client") {
		if m := prismaProviderRe.FindSubmatch(d.read("prisma/schema.prisma")); m != nil {
			d.service(dbService(string(m[1])), "datasource provider in prisma/schema.prisma")
		}
		exec := pm + " exec"
		if pm == "npm" {
			exec = "npx"
		}
		d.setup(exec+" prisma migrate deploy", "prisma in package.json")
	}
	for _, dep := range []string{"pg", "postgres", "@neondatabase/serverless"} {
		if pkg.has(dep) {
			d.service("postgres", dep+" in package.json")
		}
	}
	for _, dep := range []string{"mysql2", "mysql"} {
		if pkg.has(dep) {
			d.service("mysql", dep+" in package.json")
		}
	}
	for _, dep := range []string{"redis", "ioredis", "bullmq"} {
		if pkg.has(dep) {
			d.service("redis", dep+" in package.json")
		}
	}
	if pkg.has("nodemailer") {
		d.service("mailpit", "nodemailer in package.json")
	}
}

func dbService(provider string) string {
	if provider == "mysql" {
		return "mysql"
	}
	return "postgres"
}

func (d *detector) python() {
	deps := strings.ToLower(string(d.read("requirements.txt")) + "\n" + string(d.read("pyproject.toml")))
	switch {
	case d.exists("manage.py"):
		d.stack("python", 8000, "python manage.py runserver 0.0.0.0:8000", "manage.py (Django)")
		d.setup("python manage.py migrate --noinput", "manage.py (Django)")
	case strings.Contains(deps, "fastapi"):
		d.stack("python", 8000, "uvicorn main:app --host 0.0.0.0 --port 8000", "fastapi in the Python dependencies (main:app is a guess)")
	case strings.Contains(deps, "flask"):
		d.stack("python", 5000, "flask run --host 0.0.0.0 --port 5000", "flask in the Python dependencies")
	default:
		d.stack("python", 0, "", "Python dependency files")
	}
	d.depServices(deps, "the Python dependencies", map[string]string{
		"psycopg": "postgres", "asyncpg": "postgres", "mysqlclient": "mysql", "pymysql": "mysql", "redis": "redis",
	})
}

func (d *detector) ruby() {
	gems := strings.ToLower(string(d.read("Gemfile")))
	if strings.Contains(gems, `"rails"`) || strings.Contains(gems, `'rails'`) {
		d.stack("ruby", 3000, "bin/rails server -b 0.0.0.0 -p 3000", "rails in Gemfile")
		d.setup("bin/rails db:prepare", "rails in Gemfile")
	} else {
		d.stack("ruby", 0, "", "Gemfile")
	}
	d.depServices(gems, "Gemfile", map[string]string{`"pg"`: "postgres", `'pg'`: "postgres", "mysql2": "mysql", "redis": "redis"})
}

func (d *detector) golang() {
	mod := string(d.read("go.mod"))
	d.stack("go", 8080, "go run .", "go.mod (8080 is a guess)")
	d.depServices(mod, "go.mod", map[string]string{"github.com/jackc/pgx": "postgres", "github.com/lib/pq": "postgres", "github.com/go-sql-driver/mysql": "mysql", "github.com/redis/go-redis": "redis"})
}

// depServices adds a service for each marker found in deps.
func (d *detector) depServices(deps, where string, markers map[string]string) {
	for _, marker := range slices.Sorted(maps.Keys(markers)) {
		if strings.Contains(deps, marker) {
			d.service(markers[marker], strings.Trim(marker, `"'`)+" in "+where)
		}
	}
}
