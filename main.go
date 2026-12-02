package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}

	store := NewStore(dataDir)
	if err := store.Load(); err != nil {
		log.Fatalf("load store: %v", err)
	}
	svc := NewService(store)
	if len(store.Rules) == 0 {
		seed(svc)
	}

	log.Printf("promo explainer listening on %s (data dir: %s)", addr, dataDir)
	log.Fatal(http.ListenAndServe(addr, newServer(svc)))
}

// seed 写入演示数据：两条在华东地区生效期重叠的规则制造冲突，
// 一条华南规则与一条例外用于展示完整页面。
func seed(svc *Service) {
	day := 24 * time.Hour
	now := time.Now().Truncate(day)
	rules := []*Rule{
		{
			Name: "会员日全场折扣", Priority: 1,
			Regions: []string{"华东", "华南"},
			Start:   now.Add(-7 * day), End: now.Add(23 * day),
			Discount: Discount{Kind: "percent", Value: 90},
		},
		{
			Name: "华东周年庆立减", Priority: 2,
			Regions: []string{"华东"},
			Start:   now, End: now.Add(14 * day),
			Discount: Discount{Kind: "fixed", Value: 30},
		},
		{
			Name: "华南新客专享", Priority: 1,
			Regions: []string{"华南"},
			Start:   now.Add(-3 * day), End: now.Add(30 * day),
			Discount: Discount{Kind: "percent", Value: 85},
		},
	}
	for _, r := range rules {
		if _, err := svc.AddRule(r); err != nil {
			log.Fatalf("seed rule: %v", err)
		}
	}
	var firstID string
	for id := range svc.store.Rules {
		firstID = id
		break
	}
	if _, err := svc.AddException(firstID, "华东", "虚拟充值类目"); err != nil {
		log.Fatalf("seed exception: %v", err)
	}
}
