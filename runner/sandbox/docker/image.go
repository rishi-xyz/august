package docker

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
)

// maxMetadata bounds the JSON files of an image tarball.
const maxMetadata = 1 << 20

// imageRepo is the repository loaded images are named in, one per sandbox.
func imageRepo(runID string) string { return "august-run-" + runID }

// imageIDRe matches an image ID or ID prefix, which the daemon resolves to
// any local image.
var imageIDRe = regexp.MustCompile(`^(sha256:)?[0-9a-f]+$`)

// checkImageRef refuses an image another sandbox loaded. The daemon uses a
// local image before pulling, so without this a container could start from
// another run's build, under any spelling of its name or by its ID.
func checkImageRef(ref, own string) error {
	if imageIDRe.MatchString(ref) {
		return fmt.Errorf("%w: image %q: start images by name, not by ID", sandbox.ErrInvalid, ref)
	}
	name, _, _ := strings.Cut(ref, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	for _, prefix := range []string{"docker.io/library/", "index.docker.io/library/", "docker.io/", "index.docker.io/", "library/"} {
		name = strings.TrimPrefix(name, prefix)
	}
	if strings.HasPrefix(name, "august-run-") && name != own {
		return fmt.Errorf("%w: image %q belongs to another sandbox", sandbox.ErrInvalid, ref)
	}
	return nil
}

// LoadImage loads an image built in the sandbox under a sandbox-scoped name.
// The tarball came out of the sandbox, so it is untrusted: before the
// daemon sees it, its own names are replaced, or it could overwrite images
// other sandboxes use (such as the BuildKit or base images).
func (s *box) LoadImage(ctx context.Context, tarball io.Reader) (string, error) {
	unlock, err := s.use(nil)
	if err != nil {
		return "", err
	}
	defer unlock()
	s.cmu.Lock()
	s.images++
	ref := imageRepo(s.spec.RunID) + ":" + strconv.Itoa(s.images)
	s.cmu.Unlock()

	pr, pw := io.Pipe()
	go func() {
		limited := &capped{r: tarball, left: s.spec.Limits.DiskBytes}
		pw.CloseWithError(rename(limited, pw, ref))
	}()
	res, err := s.p.api.ImageLoad(ctx, pr, client.ImageLoadWithQuiet(true))
	if err != nil {
		_ = pr.CloseWithError(err)
		return "", fmt.Errorf("sandbox %s: load image: %w", s.spec.RunID, err)
	}
	defer func() { _ = res.Close() }()
	out, err := io.ReadAll(io.LimitReader(res, maxMetadata))
	if err != nil {
		return "", fmt.Errorf("sandbox %s: load image: %w", s.spec.RunID, err)
	}
	return s.p.tagLoaded(ctx, string(out), ref)
}

var (
	loadedNameRe = regexp.MustCompile(`Loaded image: ([^"\\\s]+)`)
	loadedIDRe   = regexp.MustCompile(`Loaded image ID: (sha256:[0-9a-f]{64})`)
	loadErrRe    = regexp.MustCompile(`"error(?:Detail)?":\s*(?:\{"message":)?"([^"]*)"`)
)

// tagLoaded checks the daemon's load report and makes sure ref names the
// image: the renamed tarball names it already, an unnamed OCI layout gets
// tagged by ID.
func (p *Provider) tagLoaded(ctx context.Context, report, ref string) (string, error) {
	if m := loadErrRe.FindStringSubmatch(report); m != nil {
		return "", fmt.Errorf("load image: %s", m[1])
	}
	names := loadedNameRe.FindAllStringSubmatch(report, -1)
	for _, n := range names {
		if n[1] != ref && n[1] != "docker.io/library/"+ref {
			return "", fmt.Errorf("load image: the tarball named %q after renaming", n[1])
		}
	}
	if len(names) > 0 {
		return ref, nil
	}
	ids := loadedIDRe.FindAllStringSubmatch(report, -1)
	if len(ids) != 1 {
		return "", fmt.Errorf("load image: expected one image, the daemon reported: %s", strings.TrimSpace(report))
	}
	if _, err := p.api.ImageTag(ctx, client.ImageTagOptions{Source: ids[0][1], Target: ref}); err != nil {
		return "", fmt.Errorf("load image: tag: %w", err)
	}
	return ref, nil
}

// rename copies a docker-save or OCI-layout tarball, naming its one image
// ref: manifest.json's RepoTags are replaced, index.json loses its name
// annotations, and the legacy "repositories" file is dropped.
func rename(in io.Reader, out io.Writer, ref string) error {
	return rewriteTarball(in, out, func(v any) error { return renameManifest(v, ref) }, stripNames)
}

// rewriteTarball copies an image tarball, editing manifest.json and
// index.json and dropping "repositories".
func rewriteTarball(in io.Reader, out io.Writer, manifest, index func(any) error) error {
	tr, tw := tar.NewReader(in), tar.NewWriter(out)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return tw.Close()
		}
		if err != nil {
			return fmt.Errorf("read image tarball: %w", err)
		}
		var body []byte
		switch strings.TrimPrefix(h.Name, "./") {
		case "repositories":
			continue
		case "manifest.json":
			body, err = rewriteJSON(tr, manifest)
		case "index.json":
			body, err = rewriteJSON(tr, index)
		default:
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
			if _, err := io.Copy(tw, tr); err != nil { //nolint:gosec // size is capped by the capped reader
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write(body); err != nil {
			return err
		}
	}
}

func rewriteJSON(r io.Reader, edit func(any) error) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxMetadata+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxMetadata {
		return nil, errors.New("image tarball metadata is too large")
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, fmt.Errorf("image tarball metadata: %w", err)
	}
	if err := edit(v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

func renameManifest(v any, ref string) error {
	list, ok := v.([]any)
	if !ok || len(list) != 1 {
		return errors.New("the image tarball must hold exactly one image")
	}
	entry, ok := list[0].(map[string]any)
	if !ok {
		return errors.New("malformed manifest.json")
	}
	entry["RepoTags"] = []any{ref}
	return nil
}

// nameAnnotations name an image in an OCI index.
var nameAnnotations = []string{"io.containerd.image.name", "org.opencontainers.image.ref.name"}

func stripNames(v any) error {
	index, ok := v.(map[string]any)
	if !ok {
		return errors.New("malformed index.json")
	}
	manifests, _ := index["manifests"].([]any)
	for _, m := range manifests {
		if desc, ok := m.(map[string]any); ok {
			if ann, ok := desc["annotations"].(map[string]any); ok {
				for _, k := range nameAnnotations {
					delete(ann, k)
				}
			}
		}
	}
	return nil
}

// capped fails a read past left bytes, instead of truncating silently.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return n, fmt.Errorf("%w: the image is larger than the sandbox's disk limit", sandbox.ErrOverBudget)
	}
	return n, err
}

// removeImages deletes the names loaded into runID's sandbox. It removes
// tags, never image IDs: a build can produce an image identical to one
// other sandboxes use (an unchanged base image), and deleting by ID would
// delete it for them too. The daemon frees the image once no tag is left.
func (p *Provider) removeImages(ctx context.Context, runID string) error {
	repo := imageRepo(runID)
	list, err := p.api.ImageList(ctx, client.ImageListOptions{Filters: client.Filters{}.Add("reference", repo)})
	if err != nil {
		return fmt.Errorf("sandbox %s: list images: %w", runID, err)
	}
	for _, img := range list.Items {
		for _, tag := range img.RepoTags {
			if !strings.HasPrefix(tag, repo+":") {
				continue
			}
			if _, err := p.api.ImageRemove(ctx, tag, client.ImageRemoveOptions{PruneChildren: true}); err != nil && !cerrdefs.IsNotFound(err) {
				return fmt.Errorf("sandbox %s: remove image %s: %w", runID, tag, err)
			}
		}
	}
	return nil
}

// sweepImages removes images of sandboxes whose network is gone (destroyed
// or swept, perhaps by a runner that crashed between the two steps).
func (p *Provider) sweepImages(ctx context.Context) error {
	list, err := p.api.ImageList(ctx, client.ImageListOptions{Filters: client.Filters{}.Add("reference", "august-run-*")})
	if err != nil {
		return fmt.Errorf("sweep: list images: %w", err)
	}
	seen := map[string]bool{}
	for _, img := range list.Items {
		for _, tag := range img.RepoTags {
			repo, _, _ := strings.Cut(tag, ":")
			runID, ok := strings.CutPrefix(repo, "august-run-")
			if !ok || seen[runID] {
				continue
			}
			seen[runID] = true
			if _, err := p.api.NetworkInspect(ctx, "august-run-"+runID, client.NetworkInspectOptions{}); cerrdefs.IsNotFound(err) {
				if err := p.removeImages(ctx, runID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
