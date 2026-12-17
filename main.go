package main

import (
	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	bootstrap.UseInstallDir()
	laravel.Run(bootstrap.Options())
}
