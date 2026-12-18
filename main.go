// pcb-exploder —— Go 1.20 本地服务版。
//
// 目标：Windows 7 离线运行（Go 1.20 为最后一个支持 Win7 的 Go 版本）。
// 单个 exe 内嵌 Vue 前端（go:embed），启动本地 HTTP 服务并自动打开系统浏览器，
// 替代原 Electron 22 方案（82MB → 约 15MB）。
//
// 前置条件：目标机器需有支持 WebGL2 的浏览器（Win7 上为 Chrome/Edge 109）。
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pcb-exploder/internal/config"
	"pcb-exploder/internal/server"
)

//go:embed all:web/dist
var distFS embed.FS

// version 由打包脚本通过 -ldflags "-X main.version=..." 注入；开发态为 dev
var version = "dev"

// 默认端口起点：被占用时向后自动探测
const defaultPortBase = 5013

// listenOn 绑定监听地址：指定端口则精确使用；未指定（0）则从 defaultPortBase
// 起向后探测第一个空闲端口。
func listenOn(host string, port int) (net.Listener, error) {
	if port > 0 {
		return net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	}
	const probeLimit = 20
	var lastErr error
	for p := defaultPortBase; p < defaultPortBase+probeLimit; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, p))
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("%d~%d 端口均被占用: %w", defaultPortBase, defaultPortBase+probeLimit-1, lastErr)
}

func main() {
	port := flag.Int("port", 0, "监听端口（默认从 5013 起自动探测空闲端口；指定则精确使用）")
	host := flag.String("host", "127.0.0.1", "监听地址（默认仅本机）")
	noBrowser := flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	flag.Parse()

	// 首次运行：在 exe 旁写一份默认 pdf-config.json，方便用户修改（与 Electron 版行为一致）
	if cfgPath := config.EnsureDefaultConfig(); cfgPath != "" {
		log.Printf("PDF 边距配置: %s", cfgPath)
	}

	dist, err := fs.Sub(distFS, "web/dist")
	if err != nil {
		log.Fatalf("内嵌前端资源不可用: %v", err)
	}
	handler := server.New(dist)

	ln, err := listenOn(*host, *port)
	if err != nil {
		log.Fatalf("端口监听失败: %v", err)
	}
	url := browseURL(*host, ln)

	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务异常退出: %v", err)
		}
	}()

	fmt.Println("==================================================")
	fmt.Println("  PCB 爆炸图查看器 (Go 版)")
	if version != "dev" {
		fmt.Printf("  版本: %s\n", version)
	}
	fmt.Printf("  地址: %s\n", url)
	fmt.Println("  Ctrl+C 退出")
	fmt.Println("  提示: 需使用支持 WebGL2 的浏览器（Win7 为 Chrome/Edge 109）")
	fmt.Println("==================================================")

	if !*noBrowser {
		// 稍等服务稳定后拉起浏览器
		time.Sleep(300 * time.Millisecond)
		if err := server.OpenBrowser(url); err != nil {
			log.Printf("自动打开浏览器失败（请手动访问 %s）: %v", url, err)
		}
	}

	// Ctrl+C / 终止信号 → 优雅退出
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	log.Println("正在退出…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("服务关闭超时: %v", err)
	}
}

// browseURL 生成自动打开的地址；监听 0.0.0.0/:: 时浏览器应访问本机回环地址。
func browseURL(host string, ln net.Listener) string {
	if ta, ok := ln.Addr().(*net.TCPAddr); ok && (host == "0.0.0.0" || host == "::" || host == "") {
		return fmt.Sprintf("http://127.0.0.1:%d/", ta.Port)
	}
	return fmt.Sprintf("http://%s/", ln.Addr().String())
}
