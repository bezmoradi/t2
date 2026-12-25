package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/bezmoradi/t2/internal/app"
	"github.com/bezmoradi/t2/internal/hotkeys"
	"github.com/bezmoradi/t2/internal/speechfiles"
	"github.com/bezmoradi/t2/internal/transcription"
	"github.com/bezmoradi/t2/internal/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == transcription.HelperCommand {
		if err := transcription.RunHelper(os.Args[2:]); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}

	var (
		downloadModel = flag.Bool("download-model", false, "Download the speech model without asking, then exit")
		showVersion   = flag.Bool("version", false, "Show current version")
		verbose       = flag.Bool("v", false, "Print per-recording diagnostics (timings, chunks, paste)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("T2 (Talk to Text) %s\n", version.VERSION)
		return
	}

	if err := hotkeys.Supported(); err != nil {
		log.Fatalf("%v", err)
	}

	instanceLock, err := app.LockInstance()
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer instanceLock.Close()

	speech, err := speechfiles.ForThisComputer()
	if err != nil {
		log.Fatalf("%v", err)
	}
	model, installed, err := speech.Installed()
	if err != nil {
		log.Fatalf("Failed to find the speech model: %v", err)
	}
	if *downloadModel && installed {
		fmt.Println("✅ The speech model is already downloaded")
		return
	}
	if !installed {
		if !*downloadModel {
			askToDownload(speech)
		}
		download(speech)
	}
	if *downloadModel {
		return
	}

	go func() {
		if checked := version.NotifyIfOutdated(os.Stdout); checked && *verbose {
			fmt.Println("   [v] update check finished")
		}
	}()

	if err := app.NewDaemon(model, *verbose).Run(); err != nil {
		log.Fatalf("Daemon error: %v", err)
	}
}

func askToDownload(speech speechfiles.Set) {
	fmt.Println("🎧 t2 transcribes on this computer, with no account, no key and no cost.")
	fmt.Printf("   It needs its %s: a single download of %d MB.\n", speech.Description, speech.DownloadMB())

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		log.Fatalf("The speech model isn't downloaded yet, and there is no terminal to ask on. Run: %s", speechfiles.DownloadCommand)
	}

	fmt.Print("   Download it now? (y/n): ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	if err != nil || (answer != "y" && answer != "yes") {
		log.Fatalf("Nothing was downloaded. To download it later, run: %s", speechfiles.DownloadCommand)
	}
}

func download(speech speechfiles.Set) {
	folder, err := speechfiles.Folder()
	if err != nil {
		log.Fatalf("Failed to find your home folder: %v", err)
	}
	fmt.Printf("⬇️  Downloading %d MB into %s\n", speech.DownloadMB(), folder)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = speech.Download(ctx, os.Stdout)
	if errors.Is(err, context.Canceled) {
		log.Fatal("The download was stopped, and the unfinished files were deleted.")
	}
	if err != nil {
		log.Fatalf("Download failed: %v\nTo try again, run: %s", err, speechfiles.DownloadCommand)
	}
	fmt.Println("✅ Downloaded and checked. From now on t2 transcribes without a network connection.")
}
