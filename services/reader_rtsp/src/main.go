package main

import (
	"os"

	"reader_rtsp/endpoint"

	"slab.k-telecom.org/ml_group/common/kt_toolkit_go.git/configs"
)

func main() {
	err := configs.SetLogsOutput(os.Getenv("LOGS_FILE_PATH"))
	if err != nil {
		panic(err)
	}

	endpoint.NewRouter().Router.Run(os.Getenv("HTTP_LISTEN_ADDRESS"))
}
