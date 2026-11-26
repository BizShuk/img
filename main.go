package main

import (
	"github.com/bizshuk/img/cmd"
	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
)

func main() {
	config.Default()
	defer svc.ShutdownVips()
	cmd.Execute()
}
