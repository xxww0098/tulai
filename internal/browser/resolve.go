package browser

import (
	"context"
	"errors"
	"net/http"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/internal/appdata"
	"github.com/xxww0098/tulai/internal/netproxy"
)

func ConfigDir() string {
	dir, err := appdata.Dir()
	if err != nil {
		return ""
	}
	return dir
}

func EnsureRuntime(ctx context.Context, dataDir string, progress func(kernel.Progress)) (kernel.Runtime, error) {
	proxy, err := ResolveCurrentProxy()
	if err != nil {
		return kernel.Runtime{}, err
	}
	return kernel.Ensure(ctx, dataDir, proxy, progress)
}

func CheckRuntimeUpdate(ctx context.Context, dataDir string) (string, error) {
	release, err := AvailableRuntimeUpdate(ctx, dataDir)
	if err != nil || release == nil {
		return "", err
	}
	return release.Version, nil
}

func AvailableRuntimeUpdate(ctx context.Context, dataDir string) (*kernel.Release, error) {
	rt, ok := kernel.Installed(dataDir)
	if !ok {
		return nil, nil
	}
	proxy, err := ResolveCurrentProxy()
	if err != nil {
		return nil, err
	}
	return runtimeUpdate(ctx, rt, proxy)
}

func runtimeUpdate(ctx context.Context, rt kernel.Runtime, proxy string) (*kernel.Release, error) {
	client := &http.Client{Transport: &http.Transport{
		Proxy:             netproxy.HTTPProxyFunc(proxy, http.ProxyFromEnvironment),
		ForceAttemptHTTP2: true,
	}}
	defer client.CloseIdleConnections()
	return rt.AvailableUpdate(ctx, client)
}

func UpdateRuntime(ctx context.Context, dataDir string, selected *kernel.Release, progress func(kernel.Progress)) (kernel.Runtime, error) {
	rt, ok := kernel.Installed(dataDir)
	if !ok {
		return kernel.Runtime{}, errors.New("请先安装 Chromium")
	}
	proxy, err := ResolveCurrentProxy()
	if err != nil {
		return kernel.Runtime{}, err
	}
	if selected == nil {
		selected, err = runtimeUpdate(ctx, rt, proxy)
		if err != nil {
			return kernel.Runtime{}, err
		}
		if selected == nil {
			return rt, nil
		}
	}
	return rt.Update(ctx, proxy, *selected, progress)
}
