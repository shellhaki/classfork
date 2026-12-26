// Command shell opens an interactive shell in a machine, kept by name so
// running it again joins the same shell.
//
// Usage: shell <machine-id>
package main

import (
	"context"
	"io"
	"log"
	"os"
	"os/signal"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatalf("usage: shell <machine-id>")
	}
	// This context lives as long as the shell, so it is not a request
	// context; Ctrl+C ends our stream and the kept shell runs on.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client, err := virtax.Connect(ctx, virtax.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	process, joined, err := client.Inside.Attach(ctx, virtax.MachineID(os.Args[1]), virtax.Command{
		Args:     []string{"sh"},
		Terminal: &virtax.Size{Columns: 80, Rows: 24},
		Stdout:   os.Stdout,
		Keep:     "shell-" + os.Args[1],
	})
	if err != nil {
		log.Fatal(err)
	}
	if joined {
		log.Println("joined the shell that was already running")
	}
	go func() {
		_, _ = io.Copy(process, os.Stdin)
		_ = process.CloseInput()
	}()
	exit, err := process.Wait()
	if err != nil {
		log.Fatal(err)
	}
	log.Println("exit", exit.Code, exit.Signal)
}
