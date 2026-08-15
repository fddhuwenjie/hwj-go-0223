package main

import (
	"log"
	"net/http"
	"os"

	"github.com/huwenjie/hwj-go-0223/internal/crowdfund"
)

func main() {
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	log.Printf("众筹承诺服务监听 %s", address)
	log.Fatal(http.ListenAndServe(address, crowdfund.NewHTTPHandler(crowdfund.NewService(nil))))
}
