package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"time"

	"relaygen/internal/web"
)

func main() {
	// Поддержка подкоманд: relaygen [serve] [--listen ...] [--data ...]
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	}
	listen := flag.String("listen", "127.0.0.1:8080", "адрес прослушивания")
	dataDir := flag.String("data", "./data", "каталог данных")
	flag.Parse()

	srv, err := web.NewServer(*dataDir)
	if err != nil {
		log.Fatalf("init: %v", err)
	}
	addr, err := srv.Start(*listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	fmt.Printf("RelayGen запущен: http://%s\n", addr)

	if *listen == "127.0.0.1:8080" || len(os.Args) == 1 {
		go openBrowser("http://" + addr)
	}
	select {}
}

func openBrowser(url string) {
	time.Sleep(400 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("не удалось открыть браузер: %v", err)
	}
}
