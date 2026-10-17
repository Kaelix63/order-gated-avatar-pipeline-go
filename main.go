package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		log.Fatal("set INFRAI_API_KEY")
	}
	base := os.Getenv("INFRAI_BASE_URL")
	if base == "" {
		base = "https://api.infrai.cc"
	}
	p := &pipeline{client: &client{key: key, base: base, http: http.DefaultClient}}
	http.HandleFunc("POST /orders/{order_id}/avatar", p.handleAvatar)
	log.Fatal(http.ListenAndServe(":8080", nil))
}
