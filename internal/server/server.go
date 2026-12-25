// Package server 提供 Go 版 pcb-exploder 的本地 HTTP 服务：
// REST API（ODB++ 解析、页边距配置）+ 内嵌 Vue 前端静态资源。
package server

import (
	"archive/zip"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"pcb-exploder/internal/config"
	"pcb-exploder/internal/odb"
)

// maxUploadSize 上传体积上限（256MB，覆盖大型 ODB++ 工程）。
const maxUploadSize = 256 << 20

// New 构建完整的 HTTP 处理器。distFS 为内嵌的 web/dist 文件系统。
func New(distFS fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/odb/parse", handleParse)
	mux.HandleFunc("/api/config/margins", handleMargins)
	mux.HandleFunc("/api/drc/rules", handleDrcRules)
	mux.HandleFunc("/api/drc/run", handleDrcRun)
	mux.HandleFunc("/drc", handleDrcPage)
	mux.HandleFunc("/drc/", handleDrcPage)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", staticHandler(distFS))
	return logRequests(mux)
}

// statusRecorder 记录响应状态码，供请求日志使用。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// 静态资源不刷屏；API 与错误响应记录方法、路径、状态与耗时
		if strings.HasPrefix(r.URL.Path, "/api/") || rec.status >= 400 {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// handleParse 解析上传的 ODB++ 数据。
// 两种提交方式：
//  1. 单个 zip 文件（字段 file）——服务端解压；
//  2. 多个零散文件（字段 files，filename 为 zip 内相对路径，'/' 分隔）——目录拖入场景。
func handleParse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "上传数据读取失败："+err.Error())
		return
	}
	defer r.MultipartForm.RemoveAll() // 清理 multipart 落盘的临时文件

	var entries []odb.FileEntry

	if files := r.MultipartForm.File["file"]; len(files) > 0 {
		// zip 模式
		fh := files[0]
		f, err := fh.Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "zip 文件读取失败："+err.Error())
			return
		}
		defer f.Close()
		// multipart.File 实现 io.ReaderAt，直接按需读取中央目录，无需把整包再读入内存
		zr, err := zip.NewReader(f, fh.Size)
		if err != nil {
			writeError(w, http.StatusBadRequest, "不是有效的 zip 文件："+err.Error())
			return
		}
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() {
				continue
			}
			rc, err := zf.Open()
			if err != nil {
				writeError(w, http.StatusBadRequest, "zip 条目读取失败 "+zf.Name+"："+err.Error())
				return
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				writeError(w, http.StatusBadRequest, "zip 条目读取失败 "+zf.Name+"："+err.Error())
				return
			}
			entries = append(entries, odb.FileEntry{Path: zf.Name, Bytes: data})
		}
	} else if files := r.MultipartForm.File["files"]; len(files) > 0 {
		// 零散文件模式（目录拖入）
		for _, fh := range files {
			f, err := fh.Open()
			if err != nil {
				writeError(w, http.StatusBadRequest, "文件读取失败 "+fh.Filename+"："+err.Error())
				return
			}
			data, err := io.ReadAll(f)
			_ = f.Close()
			if err != nil {
				writeError(w, http.StatusBadRequest, "文件读取失败 "+fh.Filename+"："+err.Error())
				return
			}
			entries = append(entries, odb.FileEntry{Path: filepath.ToSlash(fh.Filename), Bytes: data})
		}
	} else {
		writeError(w, http.StatusBadRequest, "未找到上传内容（需要 zip 文件或 files 字段）")
		return
	}

	design, err := odb.Parse(entries)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, design)
}

// handleMargins 返回图纸 PDF 页边距配置（对应 electron 主进程的 pdf-config:margins）。
func handleMargins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	margins, source := config.ReadMargins()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"margins": margins,
		"source":  source,
	})
}

// placeholderHTML 前端未构建时的占位页（web/dist 内只有 .gitkeep 时生效）。
const placeholderHTML = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="UTF-8"><title>PCB 爆炸图查看器</title></head>
<body style="font-family:sans-serif;padding:40px;line-height:1.8">
<h2>前端尚未构建</h2>
<p>Go 服务已正常运行。请先构建前端：</p>
<pre>cd web &amp;&amp; npm install &amp;&amp; npm run build</pre>
<p>然后重新编译：<code>go build -o pcb-exploder.exe .</code></p>
</body></html>`

// staticHandler 托管内嵌的 Vue 构建产物；未命中文件时回退 index.html（SPA）。
func staticHandler(distFS fs.FS) http.HandlerFunc {
	fileServer := http.FileServer(http.FS(distFS))
	return func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if f, err := distFS.Open(p); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// 未命中：无扩展名的路径回退 index.html（SPA）；index.html 本身缺失时给占位页
		if p == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(placeholderHTML))
			return
		}
		if filepath.Ext(p) == "" {
			r2 := new(http.Request)
			*r2 = *r
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		http.NotFound(w, r)
	}
}
