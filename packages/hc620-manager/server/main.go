package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/cgi"
	"os"
	"time"
)

func main() {
	if err := os.Setenv("PATH", commandPath); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("GATEWAY_INTERFACE") != "" && os.Getenv("REQUEST_METHOD") != "" {
		if err := cgi.Serve(http.HandlerFunc(cgiBridge)); err != nil {
			log.Print(err)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "remove-service" {
		if err := removalCLI(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "map-sectors" {
		n, err := mappingSectors(os.Args[2], os.Args[3])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(n)
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("usage: hc620-manager serve|gateway|quiesce|purge")
	}
	var err error
	switch os.Args[1] {
	case "check-clean":
		err = serviceResidue()
	case "bootstrap-start":
		err = bootstrapStart()
	case "bootstrap-serve":
		err = bootstrapServe()
	case "bootstrap-stop":
		err = bootstrapRequest("/stop")
	case "bootstrap-status":
		err = bootstrapRequest("/status")
	case "serve":
		err = serve()
	case "gateway":
		err = gateway()
	case "quiesce":
		err = rootRequest("/quiesce")
	case "package-start", "package-stop", "package-status":
		err = rootRequest("/" + os.Args[1])
	case "release-modules":
		if os.Geteuid() != 0 {
			log.Fatal("root required")
		}
		err = unloadModules()
	case "ready":
		for attempt := 0; attempt < 120; attempt++ {
			if err = rootRequest("/ready"); err == nil {
				return
			}
			time.Sleep(time.Second)
		}
	case "purge":
		if os.Geteuid() != 0 {
			log.Fatal("root required")
		}
		var cfg map[string]Volume
		cfg, err = configs()
		if err == nil {
			for id := range cfg {
				if err = disableDisk(id); err != nil {
					break
				}
			}
			if err == nil {
				err = unloadModules()
			}
		}
	default:
		log.Fatal("unknown command")
	}
	if err != nil {
		log.Fatal(err)
	}
}
