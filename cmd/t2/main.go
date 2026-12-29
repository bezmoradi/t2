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
	"time"

	"golang.org/x/term"

	"github.com/bezmoradi/t2/internal/app"
	"github.com/bezmoradi/t2/internal/hotkeys"
	"github.com/bezmoradi/t2/internal/speechfiles"
	"github.com/bezmoradi/t2/internal/transcription"
	"github.com/bezmoradi/t2/internal/version"
)

const (
	detachedCommand            = "background-daemon"
	longestWaitForUpdateNotice = time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == transcription.HelperCommand {
		if err := transcription.RunHelper(os.Args[2:]); err != nil {
			log.Fatalf("%v", err)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == detachedCommand {
		if err := runDetached(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "stop" {
		if err := hotkeys.Supported(); err != nil {
			log.Fatal(err)
		}
		if err := app.Stop(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("t2 stopped")
		return
	}

	var (
		downloadModel = flag.Bool("download-model", false, "Download the speech model without asking, then exit")
		showVersion   = flag.Bool("version", false, "Show current version")
		foreground    = flag.Bool("foreground", false, "Run in the foreground instead of the background")
		verbose       = flag.Bool("v", false, "Run in the foreground and print per-recording diagnostics (timings, chunks, paste)")
	)
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "Usage: t2 [options] (starts in the background by default), or t2 stop")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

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

	speech, model, installed, err := installedSpeech()
	if err != nil {
		log.Fatal(err)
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

	if !*foreground && !*verbose {
		if err := instanceLock.Close(); err != nil {
			log.Fatal(err)
		}
		updateNotice := make(chan string, 1)
		go func() {
			notice, _ := version.UpdateNotice()
			updateNotice <- notice
		}()
		if err := startDetached(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("T2 Daemon Started in the background. Run t2 stop to stop it.")
		select {
		case notice := <-updateNotice:
			fmt.Print(notice)
		case <-time.After(longestWaitForUpdateNotice):
		}
		return
	}

	go func() {
		notice, checked := version.UpdateNotice()
		fmt.Print(notice)
		if checked && *verbose {
			fmt.Println("   [v] update check finished")
		}
	}()

	if err := app.NewDaemon(model, *verbose, false).Run(instanceLock, nil); err != nil {
		log.Fatalf("Daemon error: %v", err)
	}
}

func installedSpeech() (speechfiles.Set, transcription.Model, bool, error) {
	speech, err := speechfiles.ForThisComputer()
	if err != nil {
		return speechfiles.Set{}, transcription.Model{}, false, err
	}
	model, installed, err := speech.Installed()
	if err != nil {
		err = fmt.Errorf("failed to find the speech model: %w", err)
	}
	return speech, model, installed, err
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
