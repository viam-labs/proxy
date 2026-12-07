package main

import (
	toggleswitch "go.viam.com/rdk/components/switch"
	"go.viam.com/rdk/module"
	"go.viam.com/rdk/resource"

	"proxy"
)

func main() {
	module.ModularMain(resource.APIModel{API: toggleswitch.API, Model: proxy.ProxySwitch})
}
