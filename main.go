// Command deplicense 启动依赖清单与许可证治理服务。
// 后端仅使用 Go 1.24 标准库；清单页为原生 HTML/JavaScript（static/）。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"deplicense/internal/ledger"
)

//go:embed static
var staticAssets embed.FS

//go:embed data/seed/manifest.json
var seedManifest []byte

func main() {
	addr := flag.String("addr", "", "HTTP 监听地址（默认 :8080，或使用 PORT 环境变量）")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	flag.Parse()

	explicitAddr := *addr != ""
	if *addr == "" {
		if port := os.Getenv("PORT"); port != "" {
			*addr = ":" + port
		} else {
			*addr = ":8080"
		}
	}

	store, err := ledger.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("打开 JSON 存储失败: %v", err)
	}
	svc := ledger.NewService(store, ledger.NewMock())

	if res, bootstrapped, err := svc.Bootstrap(seedManifest); err != nil {
		log.Fatalf("首次导入内置清单失败: %v", err)
	} else if bootstrapped {
		log.Printf("首次启动已导入内置示例清单：%s", res.Event.Summary)
	} else {
		log.Printf("检测到已有数据目录 %s，跳过示例导入", *dataDir)
	}

	webFS, err := fs.Sub(staticAssets, "static")
	if err != nil {
		log.Fatalf("加载静态资源失败: %v", err)
	}
	handler := ledger.NewHandler(svc, webFS, seedManifest)

	listener, err := net.Listen("tcp", *addr)
	displayAddr := *addr
	if err != nil {
		// 共享环境中 :8080 可能被其他进程占用；仅在使用内置默认且未显式指定时回退随机端口。
		if *addr == ":8080" && !explicitAddr && os.Getenv("PORT") == "" {
			listener, err = net.Listen("tcp", ":0")
			if err == nil {
				if tcpAddr, ok := listener.Addr().(*net.TCPAddr); ok {
					displayAddr = fmt.Sprintf(":%d", tcpAddr.Port)
				} else {
					displayAddr = listener.Addr().String()
				}
				log.Printf("默认端口 :8080 不可用，已回退到随机端口 %s", displayAddr)
			}
		}
		if err != nil {
			log.Fatalf("监听 %s 失败: %v", *addr, err)
		}
	}

	srv := &http.Server{
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("依赖清单与许可证治理服务已启动：http://localhost%s （数据目录 %s）", displayAddr, *dataDir)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP 服务退出: %v", err)
	}
}
