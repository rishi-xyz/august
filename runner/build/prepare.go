package build

import (
	"errors"
	"os"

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
		return Request{Context: repo.Tar(root, "ctx", builderUID, builderUID, nil), Dockerfile: b.Dockerfile}, nil
	case b.Preset != "":
		file, err := detect.Dockerfile(root.FS(), c)
		if err != nil {
			return Request{}, &Error{Reason: err.Error()}
		}
		extra := map[string]string{detect.PresetDockerfile: file}
		return Request{Context: repo.Tar(root, "ctx", builderUID, builderUID, extra), Dockerfile: detect.PresetDockerfile}, nil
	case b.Compose != "":
		return Request{}, &Error{Reason: "compose files are not supported yet: set app.build.dockerfile or app.build.preset"}
	}
	return Request{}, errors.New("build: the config names nothing to build")
}
