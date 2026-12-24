package build

import (
	"errors"
	"os"
	"path"

	"github.com/august-dev/august/runner/compose"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
	"github.com/august-dev/august/runner/repo"
)

// Prepare makes the build request for the checkout in root: its own
// Dockerfile, or one generated for its preset, so both build the same way.
// The caller closes Context.
func Prepare(root *os.Root, c config.Config) (Request, error) {
	b := c.App.Build
	switch {
	case b.Dockerfile != "":
		return Request{Context: repo.Tar(root, "ctx", builderUID, builderUID, nil, repo.DockerIgnore(root, "", b.Dockerfile)), Dockerfile: b.Dockerfile}, nil
	case b.Preset != "":
		file, err := detect.Dockerfile(root.FS(), c)
		if err != nil {
			return Request{}, &Error{Reason: err.Error()}
		}
		extra := map[string]string{detect.PresetDockerfile: file}
		// Presets install packages themselves; those of this machine may not even run in the image.
		ignore := repo.DockerIgnore(root, "", detect.PresetDockerfile, "**/node_modules")
		return Request{Context: repo.Tar(root, "ctx", builderUID, builderUID, extra, ignore), Dockerfile: detect.PresetDockerfile}, nil
	case b.Compose != "":
		return Request{}, errors.New("build: a compose app is built per service (ForService)")
	}
	return Request{}, errors.New("build: the config names nothing to build")
}

// ForService makes the build request for a compose service built from the
// repository. The caller closes Context.
func ForService(root *os.Root, b compose.Build) Request {
	file := path.Join(b.Context, b.Dockerfile)
	return Request{
		Context:    repo.Tar(root, "ctx", builderUID, builderUID, nil, repo.DockerIgnore(root, b.Context, file)),
		Dockerfile: file, Dir: b.Context, Args: b.Args,
	}
}
