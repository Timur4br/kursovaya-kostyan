package main

import (
	"log"
	"net"
	"os"

	"reader_rtsp/configs"
	"reader_rtsp/endpoint"
	"reader_rtsp/manager"
)

func main() {
	configs.InitLogging()

	// Queue incoming edits on the socket while the initial list is loaded.
	listener, err := net.Listen("tcp", os.Getenv("HTTP_LISTEN_ADDRESS"))
	if err != nil {
		log.Fatal(err)
	}
	m, err := manager.NewManager()
	if err != nil {
		log.Fatal(err)
	}
	if err := endpoint.NewRouter(m).Router.RunListener(listener); err != nil {
		log.Fatal(err)
	}
}
