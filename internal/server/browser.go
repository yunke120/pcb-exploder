package server

import (
	"os/exec"
	"runtime"
)

// OpenBrowser 用系统默认浏览器打开 url。失败时返回错误（调用方降级为打印地址）。
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		// rundll32 是 Win7 兼容的标准方式，跟随用户默认浏览器
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
