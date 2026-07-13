package main

import (
	"strings"

	"dagger/tesla-sungrow-charge-controller/internal/dagger"
	"path/filepath"
)

type TeslaSungrowChargeController struct{}

// Build the Tesla Sungrow Charge Controller image
func (c *TeslaSungrowChargeController) Build(
	// Tesla Sungrow Charge Controller source directory
	src *dagger.Directory,
	// Go version
	// https://hub.docker.com/_/golang
	// +default="v1.25.2"
	goVersion string,
	// Target platform for the built image
	// +default="linux/amd64"
	platform string,
) *dagger.Container {
	const (
		pathUsrLocalBin = "/usr/local/bin"
	)
	var (
		containerOpts = dagger.ContainerOpts{
			Platform: dagger.Platform(platform),
		}
		goModCache = dag.CacheVolume("go-mod-cache")
	)

	builder := dag.
		Container(containerOpts).
		From("golang:"+strings.TrimPrefix(goVersion, "v")).
		WithMountedCache("/go/pkg/mod", goModCache).
		WithDirectory("/go/tesla-sungrow-charge-controller", src).
		WithExec([]string{
			"go", "build", "-C", "tesla-sungrow-charge-controller", "-o", "./build/tesla-sungrow-charge-controller", ".",
		})

	return dag.
		Container(containerOpts).
		From("cgr.dev/chainguard/wolfi-base:latest").
		WithExec([]string{
			"mkdir", "-p", pathUsrLocalBin,
		}).
		WithFile(filepath.Join(pathUsrLocalBin, "tesla-sungrow-charge-controller"),
			builder.File("/go/tesla-sungrow-charge-controller/build/tesla-sungrow-charge-controller")).
		WithExec([]string{
			"apk", "add", "--no-cache", "bash",
		})
}
