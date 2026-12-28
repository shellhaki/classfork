package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/shellhaki/classfork/internal/api"
	"github.com/shellhaki/classfork/internal/machines"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var m machines.Machines
	switch os.Getenv("MACHINES") {
	case "fake":
		fails, err := strconv.ParseFloat(env("FAKE_FAILS", "0"), 64)
		if err != nil || !(fails >= 0 && fails <= 1) {
			return errors.New("invalid FAKE_FAILS")
		}
		m = api.NewFake(fails)
	case "virtax":
		real, closeClient, err := machines.Connect(ctx)
		if err != nil {
			return errors.New("virtax connection failed")
		}
		defer closeClient()
		m = real
	default:
		return errors.New("set MACHINES to fake or virtax")
	}
	db, err := api.OpenDB(env("DB_PATH", "classfork.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	hub := api.NewHub(ctx, m)
	maxStudents, err := strconv.Atoi(env("MAX_STUDENTS", "40"))
	if err != nil || maxStudents < 1 {
		return errors.New("invalid MAX_STUDENTS")
	}
	maxClasses, err := strconv.Atoi(env("MAX_CLASSES", "8"))
	if err != nil || maxClasses < 1 {
		return errors.New("invalid MAX_CLASSES")
	}
	handler, service, err := api.New(ctx, db, m, hub, os.Getenv("SECURE_COOKIES") == "1", maxStudents, maxClasses)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              ":" + env("PORT", "3000"),
		Handler:           handler,
		ReadTimeout:       20 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		last, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(last)
	}()
	log.Print("listening on ", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-done
	service.Wait()
	return nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
