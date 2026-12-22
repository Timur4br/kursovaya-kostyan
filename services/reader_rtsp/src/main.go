package main

import (
	"os"

	"reader_rtsp/configs"
	"reader_rtsp/endpoint"
)

func main() {
	configs.InitLogging()

	endpoint.NewRouter().Router.Run(os.Getenv("HTTP_LISTEN_ADDRESS"))
}
