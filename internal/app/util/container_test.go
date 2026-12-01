package util

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/containerd/errdefs"

	"github.com/kraken-hub/kraken/internal/runtime"
	"github.com/kraken-hub/kraken/internal/store"
)

func TestResolveContainerRef(t *testing.T) {
	tests := []struct {
		ref    string
		name   string
		wantOK bool
	}{
		{ref: "service:db", name: "db.myapp", wantOK: true},
		{ref: "container:mybox", name: "mybox", wantOK: true},
		{ref: "container:db.otherapp", name: "db.otherapp", wantOK: true},
		{ref: "8.8.8.8"},
		{ref: "10.0.0.5"},
		{ref: "::1"},
		{ref: "host"},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			name, ok := ResolveContainerRef("myapp", tt.ref)
			if ok != tt.wantOK || name != tt.name {
				t.Errorf("got (%q, %v), want (%q, %v)", name, ok, tt.name, tt.wantOK)
			}
		})
	}
}

func TestResolveDNS(t *testing.T) {
	t.Run("empty input returns as-is", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		got := ResolveDNS(tk.Kraken, "myapp", nil)
		if got != nil {
			t.Errorf("got %#v, want nil", got)
		}
	})

	t.Run("static entries pass through unchanged", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		got := ResolveDNS(tk.Kraken, "myapp", []string{"8.8.8.8", "1.1.1.1"})
		want := []string{"8.8.8.8", "1.1.1.1"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("container reference resolved to IP", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				if nameOrID == "db.myapp" && networkName == GlobalNetwork {
					return "10.0.0.5", nil
				}
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveDNS(tk.Kraken, "myapp", []string{"container:db.myapp", "8.8.8.8"})
		want := []string{"10.0.0.5", "8.8.8.8"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("service reference resolved to the app's container IP", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				if nameOrID == "db.myapp" && networkName == GlobalNetwork {
					return "10.0.0.5", nil
				}
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveDNS(tk.Kraken, "myapp", []string{"service:db", "8.8.8.8"})
		want := []string{"10.0.0.5", "8.8.8.8"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("unresolvable container reference dropped with warning", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				return "", errors.New("not found")
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveDNS(tk.Kraken, "myapp", []string{"container:missing", "8.8.8.8"})
		want := []string{"8.8.8.8"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
		if !strings.Contains(tk.stdout(), "Warning") {
			t.Errorf("expected warning logged, stdout = %q", tk.stdout())
		}
	})
}

func TestResolveExtraHosts(t *testing.T) {
	t.Run("empty input returns as-is", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		got := ResolveExtraHosts(tk.Kraken, "myapp", nil)
		if got != nil {
			t.Errorf("got %#v, want nil", got)
		}
	})

	t.Run("static hostname:ip entries pass through", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		got := ResolveExtraHosts(tk.Kraken, "myapp", []string{"myhost:10.0.0.9"})
		want := []string{"myhost:10.0.0.9"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("hostname:container:name resolved to IP", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				if nameOrID == "db.myapp" && networkName == GlobalNetwork {
					return "10.0.0.5", nil
				}
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveExtraHosts(tk.Kraken, "myapp", []string{"myhost:container:db.myapp"})
		want := []string{"myhost:10.0.0.5"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("hostname:service:name resolved to the app's container IP", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				if nameOrID == "db.myapp" && networkName == GlobalNetwork {
					return "10.0.0.5", nil
				}
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveExtraHosts(tk.Kraken, "myapp", []string{"myhost:service:db", "v6host:::1"})
		want := []string{"myhost:10.0.0.5", "v6host:::1"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})

	t.Run("unresolvable entry dropped with warning", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerNetworkIPFn: func(ctx context.Context, nameOrID, networkName string) (string, error) {
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		got := ResolveExtraHosts(tk.Kraken, "myapp", []string{"myhost:container:missing", "static:1.2.3.4"})
		want := []string{"static:1.2.3.4"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %#v, want %#v", got, want)
		}
	})
}

func TestEnsureImage(t *testing.T) {
	t.Run("build policy missing skips build when image exists", func(t *testing.T) {
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageBuildFn: func(ctx context.Context, cfg *runtime.BuildOptions, out io.Writer) error {
				t.Fatal("ImageBuild should not be called")
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "kraken_myapp_web", Build: &runtime.BuildOptions{Policy: "missing"}}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("build policy missing builds when image absent", func(t *testing.T) {
		var built bool
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return false, nil },
			ImageBuildFn: func(ctx context.Context, cfg *runtime.BuildOptions, out io.Writer) error {
				built = true
				if len(cfg.Tags) == 0 || cfg.Tags[0] != "kraken_myapp_web" {
					t.Errorf("Tags = %#v", cfg.Tags)
				}
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "kraken_myapp_web", Build: &runtime.BuildOptions{Policy: "missing"}}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !built {
			t.Error("expected ImageBuild to be called")
		}
	})

	t.Run("build policy always rebuilds even when image exists", func(t *testing.T) {
		var built bool
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageBuildFn: func(ctx context.Context, cfg *runtime.BuildOptions, out io.Writer) error {
				built = true
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "kraken_myapp_web", PullPolicy: "always", Build: &runtime.BuildOptions{Policy: "always"}}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !built {
			t.Error("expected ImageBuild to be called")
		}
	})

	t.Run("build error propagates", func(t *testing.T) {
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return false, nil },
			ImageBuildFn: func(ctx context.Context, cfg *runtime.BuildOptions, out io.Writer) error {
				return errors.New("build failed")
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "kraken_myapp_web", Build: &runtime.BuildOptions{}}
		if err := EnsureImage(tk.Kraken, cfg); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("no image and no build is a no-op", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		cfg := &runtime.ContainerOptions{Name: "web.myapp"}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("pull policy always always pulls", func(t *testing.T) {
		var pulled bool
		rt := &fakeRuntime{
			ImagePullFn: func(ctx context.Context, image, platform string, out io.Writer) error {
				pulled = true
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "nginx", PullPolicy: "always"}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !pulled {
			t.Error("expected ImagePull to be called")
		}
	})

	t.Run("pull policy never skips pull regardless of existence", func(t *testing.T) {
		rt := &fakeRuntime{
			ImagePullFn: func(ctx context.Context, image, platform string, out io.Writer) error {
				t.Fatal("ImagePull should not be called")
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "nginx", PullPolicy: "never"}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("pull policy missing pulls only when absent", func(t *testing.T) {
		var pulled bool
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return false, nil },
			ImagePullFn: func(ctx context.Context, image, platform string, out io.Writer) error {
				pulled = true
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "nginx"}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !pulled {
			t.Error("expected ImagePull to be called")
		}
	})

	t.Run("pull policy missing skips pull when image exists", func(t *testing.T) {
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImagePullFn: func(ctx context.Context, image, platform string, out io.Writer) error {
				t.Fatal("ImagePull should not be called")
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "nginx"}
		if err := EnsureImage(tk.Kraken, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("pull error propagates", func(t *testing.T) {
		rt := &fakeRuntime{
			ImagePullFn: func(ctx context.Context, image, platform string, out io.Writer) error {
				return errors.New("pull failed")
			},
		}
		tk := newTestKraken(t, rt)
		cfg := &runtime.ContainerOptions{Name: "web.myapp", Image: "nginx", PullPolicy: "always"}
		if err := EnsureImage(tk.Kraken, cfg); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestStartContainers(t *testing.T) {
	t.Run("starts filtered service only", func(t *testing.T) {
		var started []string
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{
					{ID: "1", Name: "web.myapp", Labels: map[string]string{LabelService: "web"}},
					{ID: "2", Name: "db.myapp", Labels: map[string]string{LabelService: "db"}},
				}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error {
				started = append(started, id)
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := StartContainers(tk.Kraken, "myapp", "web"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(started, []string{"1"}) {
			t.Errorf("started = %v, want [1]", started)
		}
	})

	t.Run("starts all when no filter", func(t *testing.T) {
		var started []string
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{
					{ID: "1", Name: "web.myapp", Labels: map[string]string{LabelService: "web"}},
					{ID: "2", Name: "db.myapp", Labels: map[string]string{LabelService: "db"}},
				}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error {
				started = append(started, id)
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := StartContainers(tk.Kraken, "myapp", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		sort.Strings(started)
		if !reflect.DeepEqual(started, []string{"1", "2"}) {
			t.Errorf("started = %v, want [1 2]", started)
		}
	})

	t.Run("start error is logged, not fatal", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{{ID: "1", Name: "web.myapp", Labels: map[string]string{LabelService: "web"}}}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error {
				return errors.New("boom")
			},
		}
		tk := newTestKraken(t, rt)
		if err := StartContainers(tk.Kraken, "myapp", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("ContainerList error propagates", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return nil, errors.New("boom")
			},
		}
		tk := newTestKraken(t, rt)
		if err := StartContainers(tk.Kraken, "myapp", ""); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestStopContainers(t *testing.T) {
	t.Run("stops only running containers matching filter", func(t *testing.T) {
		var stopped []string
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{
					{ID: "1", Name: "web.myapp", State: "running", Labels: map[string]string{LabelService: "web"}},
					{ID: "2", Name: "db.myapp", State: "exited", Labels: map[string]string{LabelService: "db"}},
					{ID: "3", Name: "cache.myapp", State: "running", Labels: map[string]string{LabelService: "cache"}},
				}, nil
			},
			ContainerStopFn: func(ctx context.Context, id string, timeout *time.Duration) error {
				stopped = append(stopped, id)
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := StopContainers(tk.Kraken, "myapp", "", nil); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		sort.Strings(stopped)
		if !reflect.DeepEqual(stopped, []string{"1", "3"}) {
			t.Errorf("stopped = %v, want [1 3] (exited and non-matching excluded)", stopped)
		}
	})

	t.Run("stop error is logged, not fatal", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{{ID: "1", Name: "web.myapp", State: "running", Labels: map[string]string{LabelService: "web"}}}, nil
			},
			ContainerStopFn: func(ctx context.Context, id string, timeout *time.Duration) error {
				return errors.New("boom")
			},
		}
		tk := newTestKraken(t, rt)
		if err := StopContainers(tk.Kraken, "myapp", "", nil); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestRemoveContainers(t *testing.T) {
	t.Setenv("KRAKEN_HOME", t.TempDir())

	t.Run("removes filtered service only", func(t *testing.T) {
		var removed []string
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{
					{ID: "1", Name: "web.myapp", Labels: map[string]string{LabelService: "web"}},
					{ID: "2", Name: "db.myapp", Labels: map[string]string{LabelService: "db"}},
				}, nil
			},
			ContainerRemoveFn: func(ctx context.Context, id string, opts runtime.ContainerRemoveOptions) error {
				removed = append(removed, id)
				if !opts.RemoveVolumes {
					t.Error("expected RemoveVolumes=true")
				}
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveContainers(tk.Kraken, "myapp", "db", RemoveOptions{Force: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(removed, []string{"2"}) {
			t.Errorf("removed = %v, want [2]", removed)
		}
	})

	t.Run("remove error is logged, not fatal", func(t *testing.T) {
		rt := &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{{ID: "1", Name: "web.myapp", Labels: map[string]string{LabelService: "web"}}}, nil
			},
			ContainerRemoveFn: func(ctx context.Context, id string, opts runtime.ContainerRemoveOptions) error {
				return errors.New("boom")
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveContainers(tk.Kraken, "myapp", "", RemoveOptions{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestRemoveContainersPurge(t *testing.T) {
	t.Setenv("KRAKEN_HOME", t.TempDir())

	// purgeRuntime records what gets removed. Image calls are left unset, so
	// the fake panics if an unregistered app tries to remove images.
	type removed struct{ containers, volumes, networks []string }
	purgeRuntime := func(appName string, r *removed) *fakeRuntime {
		return &fakeRuntime{
			ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
				return []runtime.ContainerInfo{
					{ID: "c-web", Name: "web." + appName, Labels: map[string]string{LabelService: "web"}},
				}, nil
			},
			ContainerRemoveFn: func(ctx context.Context, id string, opts runtime.ContainerRemoveOptions) error {
				r.containers = append(r.containers, id)
				return nil
			},
			VolumeListFn: func(ctx context.Context, prefix string) ([]string, error) {
				return []string{prefix + "data"}, nil
			},
			VolumeRemoveFn: func(ctx context.Context, name string, opts runtime.VolumeRemoveOptions) error {
				r.volumes = append(r.volumes, name)
				return nil
			},
			NetworkListFn: func(ctx context.Context, labels map[string]string) ([]runtime.NetworkInfo, error) {
				return nil, nil
			},
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) {
				return true, "net-id", nil
			},
			NetworkRemoveFn: func(ctx context.Context, id string) error {
				r.networks = append(r.networks, id)
				return nil
			},
		}
	}

	t.Run("unregistered app warns and removes leftovers only", func(t *testing.T) {
		var r removed
		tk := newTestKraken(t, purgeRuntime("ghostapp", &r))
		if err := RemoveContainers(tk.Kraken, "ghostapp", "", RemoveOptions{Force: true, Purge: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := tk.stdout()
		if !strings.Contains(out, "Application `ghostapp` not found.") {
			t.Errorf("missing not-found warning, got:\n%s", out)
		}
		if strings.Contains(out, "Application `ghostapp` removed.") || strings.Contains(out, "Warning removing images") {
			t.Errorf("unexpected removal message, got:\n%s", out)
		}
		if !reflect.DeepEqual(r.containers, []string{"c-web"}) {
			t.Errorf("containers = %v", r.containers)
		}
		if !reflect.DeepEqual(r.volumes, []string{"kraken_vol.ghostapp.data"}) {
			t.Errorf("volumes = %v", r.volumes)
		}
		if !reflect.DeepEqual(r.networks, []string{"net-id"}) {
			t.Errorf("networks = %v", r.networks)
		}
	})

	t.Run("unregistered app with service filter warns, no removed message", func(t *testing.T) {
		var r removed
		tk := newTestKraken(t, purgeRuntime("ghostapp", &r))
		if err := RemoveContainers(tk.Kraken, "ghostapp", "web", RemoveOptions{Force: true, Purge: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := tk.stdout()
		if !strings.Contains(out, "Application `ghostapp` not found.") {
			t.Errorf("missing not-found warning, got:\n%s", out)
		}
		if strings.Contains(out, "Service `web` in app `ghostapp` removed.") {
			t.Errorf("unexpected removal message, got:\n%s", out)
		}
		if !reflect.DeepEqual(r.volumes, []string{"kraken_vol.ghostapp.web.data"}) {
			t.Errorf("volumes = %v", r.volumes)
		}
		if r.networks != nil {
			t.Errorf("networks = %v, want none for a service purge", r.networks)
		}
	})

	t.Run("unregistered app without purge warns, removes containers only", func(t *testing.T) {
		var r removed
		tk := newTestKraken(t, purgeRuntime("ghostapp", &r))
		if err := RemoveContainers(tk.Kraken, "ghostapp", "", RemoveOptions{Force: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out := tk.stdout(); !strings.Contains(out, "Application `ghostapp` not found.") {
			t.Errorf("missing not-found warning, got:\n%s", out)
		}
		if !reflect.DeepEqual(r.containers, []string{"c-web"}) {
			t.Errorf("containers = %v", r.containers)
		}
		if r.volumes != nil || r.networks != nil {
			t.Errorf("volumes = %v, networks = %v, want none", r.volumes, r.networks)
		}
	})

	t.Run("registered app removes images and store entry", func(t *testing.T) {
		if err := store.SaveApp(&store.App{
			Key: "purgeapp",
			Value: store.AppValue{
				Path:   "/app/purgeapp",
				Config: store.AppConfig{Data: "services:\n  web:\n    image: nginx\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		var r removed
		var images []string
		rt := purgeRuntime("purgeapp", &r)
		rt.ImageExistsFn = func(ctx context.Context, image string) (bool, error) { return true, nil }
		rt.ImageRemoveFn = func(ctx context.Context, image string, opts runtime.ImageRemoveOptions) error {
			images = append(images, image)
			return nil
		}
		tk := newTestKraken(t, rt)
		if err := RemoveContainers(tk.Kraken, "purgeapp", "", RemoveOptions{Force: true, Purge: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(images, []string{"nginx"}) {
			t.Errorf("images = %v", images)
		}
		if exists, _ := store.AppExists("purgeapp"); exists {
			t.Error("store entry not deleted")
		}
		out := tk.stdout()
		if !strings.Contains(out, "Application `purgeapp` removed.") || strings.Contains(out, "not found") {
			t.Errorf("unexpected output:\n%s", out)
		}
	})
}

func TestRemoveImages(t *testing.T) {
	t.Setenv("KRAKEN_HOME", t.TempDir())

	t.Run("app not found errors", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		if err := RemoveImages(tk.Kraken, "nonexistent", ""); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("removes existing images for services, skips missing", func(t *testing.T) {
		if err := store.SaveApp(&store.App{
			Key: "removeimgapp",
			Value: store.AppValue{
				Path:   "/app/removeimgapp",
				Config: store.AppConfig{Data: "services:\n  web:\n    build: .\n  db:\n    image: postgres\n  cache:\n    image: redis\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var removedImages []string
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) {
				return image == BuiltImageName("removeimgapp", "web") || image == "postgres", nil
			},
			ImageRemoveFn: func(ctx context.Context, image string, opts runtime.ImageRemoveOptions) error {
				removedImages = append(removedImages, image)
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveImages(tk.Kraken, "removeimgapp", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{BuiltImageName("removeimgapp", "web"), "postgres"}
		if !reflect.DeepEqual(removedImages, want) {
			t.Errorf("removedImages = %v, want %v", removedImages, want)
		}
	})

	t.Run("service filter narrows removal", func(t *testing.T) {
		if err := store.SaveApp(&store.App{
			Key: "removeimgapp2",
			Value: store.AppValue{
				Path:   "/app/removeimgapp2",
				Config: store.AppConfig{Data: "services:\n  web:\n    build: .\n  worker:\n    build: .\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var removedImages []string
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageRemoveFn: func(ctx context.Context, image string, opts runtime.ImageRemoveOptions) error {
				removedImages = append(removedImages, image)
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveImages(tk.Kraken, "removeimgapp2", "worker"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{BuiltImageName("removeimgapp2", "worker")}
		if !reflect.DeepEqual(removedImages, want) {
			t.Errorf("removedImages = %v, want %v", removedImages, want)
		}
	})

	t.Run("remove image error is logged, not fatal", func(t *testing.T) {
		if err := store.SaveApp(&store.App{
			Key: "removeimgapp3",
			Value: store.AppValue{
				Path:   "/app/removeimgapp3",
				Config: store.AppConfig{Data: "services:\n  web:\n    build: .\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageRemoveFn: func(ctx context.Context, image string, opts runtime.ImageRemoveOptions) error {
				return errors.New("in use")
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveImages(tk.Kraken, "removeimgapp3", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(tk.stdout(), "Warning removing image") {
			t.Errorf("expected a removal warning to be logged, stdout = %q", tk.stdout())
		}
	})

	t.Run("conflict error (image still in use by another container) is silently skipped", func(t *testing.T) {
		if err := store.SaveApp(&store.App{
			Key: "removeimgapp4",
			Value: store.AppValue{
				Path:   "/app/removeimgapp4",
				Config: store.AppConfig{Data: "services:\n  web:\n    build: .\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		rt := &fakeRuntime{
			ImageExistsFn: func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageRemoveFn: func(ctx context.Context, image string, opts runtime.ImageRemoveOptions) error {
				return errdefs.ErrConflict.WithMessage(`conflict: unable to remove repository reference "web" (must force) - container abc123 is using its referenced image def456`)
			},
		}
		tk := newTestKraken(t, rt)
		if err := RemoveImages(tk.Kraken, "removeimgapp4", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.Contains(tk.stdout(), "Warning removing image") {
			t.Errorf("expected no removal warning for a conflict error, stdout = %q", tk.stdout())
		}
	})
}

func TestCreateContainers(t *testing.T) {
	t.Setenv("KRAKEN_HOME", t.TempDir())

	t.Run("app not found errors", func(t *testing.T) {
		tk := newTestKraken(t, &fakeRuntime{})
		if err := CreateContainers(tk.Kraken, "nonexistent", "", CreateOptions{}); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("creates container for single service without starting", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "createapp",
			Value: store.AppValue{
				Path:   appPath,
				Config: store.AppConfig{Data: "services:\n  web:\n    image: nginx\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var createdName string
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) { return true, "net-" + name, nil },
			ImageExistsFn:   func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:  func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) {
				return false, nil
			},
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				createdName = cfg.Name
				return "container-id-1", nil
			},
			NetworkConnectFn: func(ctx context.Context, networkID, containerID string, opts runtime.NetworkConnectOptions) error {
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, "createapp", "", CreateOptions{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if createdName != "web.createapp" {
			t.Errorf("createdName = %q, want web.createapp", createdName)
		}
	})

	t.Run("service networks are created and joined after the kraken networks", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "netsapp",
			Value: store.AppValue{
				Path: appPath,
				Config: store.AppConfig{Data: "networks:\n  backend:\n  shared:\n    external: true\n" +
					"services:\n  api:\n    image: nginx\n    networks:\n      shared:\n        aliases: [api.lh]\n      backend:\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var createdNets, connected []string
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) {
				if name == "kraken_net.netsapp.backend" {
					return false, "", nil
				}
				return true, "id-" + name, nil
			},
			NetworkCreateFn: func(ctx context.Context, opts runtime.NetworkCreateOptions) (string, error) {
				createdNets = append(createdNets, opts.Name)
				return "id-" + opts.Name, nil
			},
			ImageExistsFn:     func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:    func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) { return false, nil },
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				return "cid", nil
			},
			NetworkConnectFn: func(ctx context.Context, networkID, containerID string, opts runtime.NetworkConnectOptions) error {
				connected = append(connected, networkID+"="+strings.Join(opts.Aliases, ","))
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, "netsapp", "", CreateOptions{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(createdNets, []string{"kraken_net.netsapp.backend"}) {
			t.Errorf("created networks = %v", createdNets)
		}
		wantConnected := []string{
			"id-kraken_net=api.netsapp",
			"id-kraken_net.netsapp=api",
			"shared=api.lh",
			"kraken_net.netsapp.backend=",
		}
		if !reflect.DeepEqual(connected, wantConnected) {
			t.Errorf("connected = %v, want %v", connected, wantConnected)
		}
	})

	t.Run("undeclared service network errors before create", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "netsapp2",
			Value: store.AppValue{
				Path:   appPath,
				Config: store.AppConfig{Data: "services:\n  api:\n    image: nginx\n    networks:\n      - nope\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		rt := &fakeRuntime{
			NetworkExistsFn:   func(ctx context.Context, name string) (bool, string, error) { return true, "id-" + name, nil },
			ImageExistsFn:     func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:    func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) { return false, nil },
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				t.Fatal("ContainerCreate should not be called")
				return "", nil
			},
		}
		tk := newTestKraken(t, rt)
		err := CreateContainers(tk.Kraken, "netsapp2", "", CreateOptions{})
		if err == nil || !strings.Contains(err.Error(), "not declared") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("network_mode skips kraken networks and resolves service ref", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "netmodeapp",
			Value: store.AppValue{
				Path: appPath,
				Config: store.AppConfig{Data: "services:\n" +
					"  web:\n    image: nginx\n    network_mode: host\n    ports:\n      - \"8080:80\"\n" +
					"  sidecar:\n    image: busybox\n    network_mode: service:web\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		modes := map[string]string{}
		var hostPorts map[string]string
		var connects int
		rt := &fakeRuntime{
			NetworkExistsFn:   func(ctx context.Context, name string) (bool, string, error) { return true, "net-" + name, nil },
			ImageExistsFn:     func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:    func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) { return false, nil },
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				modes[cfg.Name] = cfg.NetworkMode
				if cfg.Name == "web.netmodeapp" {
					hostPorts = cfg.Ports
				}
				return "id-" + cfg.Name, nil
			},
			NetworkConnectFn: func(ctx context.Context, networkID, containerID string, opts runtime.NetworkConnectOptions) error {
				connects++
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, "netmodeapp", "", CreateOptions{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := map[string]string{"web.netmodeapp": "host", "sidecar.netmodeapp": "container:web.netmodeapp"}
		if !reflect.DeepEqual(modes, want) {
			t.Errorf("network modes = %#v, want %#v", modes, want)
		}
		if len(hostPorts) != 0 {
			t.Errorf("host mode ports = %#v, want none", hostPorts)
		}
		if !strings.Contains(tk.stdout(), "Ports of `web.netmodeapp` are ignored") {
			t.Errorf("expected ports warning, stdout = %q", tk.stdout())
		}
		if connects != 0 {
			t.Errorf("NetworkConnect called %d times, want 0", connects)
		}
	})

	t.Run("skips creation and starts when container already exists", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "createapp2",
			Value: store.AppValue{
				Path:   appPath,
				Config: store.AppConfig{Data: "services:\n  web:\n    image: nginx\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var started bool
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) { return true, "net-" + name, nil },
			ImageExistsFn:   func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:  func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) {
				return true, nil
			},
			ContainerInspectFn: func(ctx context.Context, id string) (*runtime.ContainerInfo, error) {
				return &runtime.ContainerInfo{Labels: map[string]string{LabelApp: "createapp2", LabelService: "web"}}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error {
				started = true
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, "createapp2", "", CreateOptions{Start: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !started {
			t.Error("expected existing container to be started")
		}
	})

	t.Run("existing container not managed by kraken errors without starting", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "createapp4",
			Value: store.AppValue{
				Path:   appPath,
				Config: store.AppConfig{Data: "services:\n  web:\n    image: nginx\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var started bool
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) { return true, "net-" + name, nil },
			ImageExistsFn:   func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:  func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) {
				return true, nil
			},
			ContainerInspectFn: func(ctx context.Context, id string) (*runtime.ContainerInfo, error) {
				return &runtime.ContainerInfo{Labels: map[string]string{"other.app": "createapp4"}}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error {
				started = true
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		err := CreateContainers(tk.Kraken, "createapp4", "", CreateOptions{Start: true})
		if err == nil || !strings.Contains(err.Error(), "not managed by kraken") {
			t.Fatalf("err = %v, want 'not managed by kraken' error", err)
		}
		if started {
			t.Error("unmanaged container must not be started")
		}
	})

	t.Run("service filter limits to one service", func(t *testing.T) {
		appPath := t.TempDir()
		if err := store.SaveApp(&store.App{
			Key: "createapp3",
			Value: store.AppValue{
				Path:   appPath,
				Config: store.AppConfig{Data: "services:\n  web:\n    image: nginx\n  db:\n    image: postgres\n"},
			},
		}); err != nil {
			t.Fatal(err)
		}

		var createdNames []string
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) { return true, "net-" + name, nil },
			ImageExistsFn:   func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:  func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) {
				return false, nil
			},
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				createdNames = append(createdNames, cfg.Name)
				return "cid", nil
			},
			NetworkConnectFn: func(ctx context.Context, networkID, containerID string, opts runtime.NetworkConnectOptions) error {
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, "createapp3", "db", CreateOptions{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"db.createapp3"}
		if !reflect.DeepEqual(createdNames, want) {
			t.Errorf("createdNames = %v, want %v", createdNames, want)
		}
	})
}

func TestCreateContainersProfiles(t *testing.T) {
	t.Setenv("KRAKEN_HOME", t.TempDir())

	config := "services:\n" +
		"  api:\n    image: nginx\n" +
		"  adminer:\n    image: adminer\n    profiles: [debug]\n" +
		"  mailer:\n    image: mailer\n    profiles: [mail, debug]\n" +
		"  logs:\n    image: logs\n    profiles: [ops]\n"

	// run creates containers for the profile app and returns the included services
	// (created, or existing and inspected).
	// existing names services whose container already exists (inspected as kraken-managed).
	run := func(t *testing.T, appName, serviceFilter, storedProfile string, opts CreateOptions, existing ...string) []string {
		t.Helper()
		if err := store.SaveApp(&store.App{
			Key:   appName,
			Value: store.AppValue{Path: t.TempDir(), Profile: storedProfile, Config: store.AppConfig{Data: config}},
		}); err != nil {
			t.Fatal(err)
		}
		exists := map[string]bool{}
		for _, svc := range existing {
			exists[ContainerName(appName, svc)] = true
		}
		var created []string
		rt := &fakeRuntime{
			NetworkExistsFn: func(ctx context.Context, name string) (bool, string, error) { return true, "id-" + name, nil },
			ImageExistsFn:   func(ctx context.Context, image string) (bool, error) { return true, nil },
			ImageVolumesFn:  func(ctx context.Context, image string) ([]string, error) { return nil, nil },
			ContainerExistsFn: func(ctx context.Context, nameOrID string) (bool, error) {
				return exists[nameOrID], nil
			},
			ContainerInspectFn: func(ctx context.Context, nameOrID string) (*runtime.ContainerInfo, error) {
				svc, _, _ := strings.Cut(nameOrID, ".")
				created = append(created, svc) // existing container is included (inspected, then started)
				return &runtime.ContainerInfo{Labels: map[string]string{LabelApp: appName, LabelService: svc}}, nil
			},
			ContainerStartFn: func(ctx context.Context, id string) error { return nil },
			ContainerCreateFn: func(ctx context.Context, cfg *runtime.ContainerOptions) (string, error) {
				created = append(created, cfg.Labels[LabelService])
				return "cid", nil
			},
			NetworkConnectFn: func(ctx context.Context, networkID, containerID string, opts runtime.NetworkConnectOptions) error {
				return nil
			},
		}
		tk := newTestKraken(t, rt)
		if err := CreateContainers(tk.Kraken, appName, serviceFilter, opts); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		sort.Strings(created)
		return created
	}

	tests := []struct {
		name          string
		serviceFilter string
		stored        string
		opts          CreateOptions
		existing      []string
		want          []string
	}{
		{name: "no profiles: only services without profiles", want: []string{"api"}},
		{name: "no profiles: optional service with a container is kept", existing: []string{"adminer"}, want: []string{"adminer", "api"}},
		{name: "no profiles: rebuild recreates services that existed", opts: CreateOptions{Existing: map[string]bool{"adminer": true}}, want: []string{"adminer", "api"}},
		{name: "profile debug", opts: CreateOptions{Profiles: []string{"debug"}}, want: []string{"adminer", "api", "mailer"}},
		{name: "profile mail", opts: CreateOptions{Profiles: []string{"mail"}}, want: []string{"api", "mailer"}},
		{name: "all profiles", opts: CreateOptions{Profiles: []string{"*"}}, want: []string{"adminer", "api", "logs", "mailer"}},
		{name: "profile given: existing containers of other profiles ignored", opts: CreateOptions{Profiles: []string{"mail"}, Existing: map[string]bool{"adminer": true}}, existing: []string{"logs"}, want: []string{"api", "mailer"}},
		{name: "explicit service ignores profiles", serviceFilter: "logs", want: []string{"logs"}},
		{name: "stored profile used when none given", stored: "mail", want: []string{"api", "mailer"}},
		{name: "stored profile: existing containers of other profiles ignored", stored: "mail", existing: []string{"adminer"}, want: []string{"api", "mailer"}},
		{name: "given profile overrides stored", stored: "mail", opts: CreateOptions{Profiles: []string{"ops"}}, want: []string{"api", "logs"}},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, fmt.Sprintf("profapp%d", i), tt.serviceFilter, tt.stored, tt.opts, tt.existing...)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("created %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExistingServices(t *testing.T) {
	var gotLabels map[string]string
	rt := &fakeRuntime{
		ContainerListFn: func(ctx context.Context, opts runtime.ContainerListOptions) ([]runtime.ContainerInfo, error) {
			gotLabels = opts.Labels
			if !opts.All {
				t.Error("expected stopped containers to be listed too")
			}
			return []runtime.ContainerInfo{
				{Labels: map[string]string{LabelService: "api"}},
				{Labels: map[string]string{LabelService: "adminer"}},
				{Labels: map[string]string{}},
			}, nil
		},
	}
	tk := newTestKraken(t, rt)
	got, err := ExistingServices(tk.Kraken, "myapp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, map[string]bool{"api": true, "adminer": true}) {
		t.Errorf("got %v", got)
	}
	if !reflect.DeepEqual(gotLabels, AppLabels("myapp")) {
		t.Errorf("labels = %v", gotLabels)
	}
}
