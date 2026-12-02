// Command seeddata 把本地 mock 种子数据写入指定 JSON 目录。
package main

import (
	"flag"
	"log"

	"prapproval/internal/store"
)

func main() {
	dir := flag.String("dir", "data", "种子 JSON 输出目录")
	flag.Parse()
	if err := store.WriteSeed(*dir, store.DefaultSeed()); err != nil {
		log.Fatalf("写入种子数据失败: %v", err)
	}
	log.Printf("种子数据已写入 %s", *dir)
}
