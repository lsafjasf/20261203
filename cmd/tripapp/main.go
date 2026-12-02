// tripapp 是仅依赖 Go 1.24 标准库的行程方案服务：
// 校验预算/可用性/取消规则，mock 价格与时段变化，过期标记与改期冲突重算，
// 订单与过期项由本地 JSON 文件维护，页面为原生 HTML/JavaScript。
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"tripapp/internal/mocksvc"
	"tripapp/internal/planner"
	"tripapp/internal/seed"
	"tripapp/internal/server"
	"tripapp/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	flag.Parse()

	// mock 时钟固定从一个确定性起点开始，可通过 API 推进来演示过期。
	now := time.Now()
	mock := mocksvc.New(now)

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	plnr, err := planner.New(mock, st)
	if err != nil {
		log.Fatalf("init planner: %v", err)
	}
	if err := seed.EnsureDefaultPlan(plnr, mock); err != nil {
		log.Fatalf("seed default plan: %v", err)
	}

	srv := server.New(plnr, mock)
	log.Printf("tripapp 监听 http://localhost%s，数据目录 %s", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
