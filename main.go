// Lamp Parliament: a light switch that needs a majority.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // the image is empty, so it has no time zones of its own

	"github.com/https-shubhamsahu/lamp-parliament/internal/node"
	"github.com/https-shubhamsahu/lamp-parliament/web"
)

var version = "dev"

func main() {
	log.SetFlags(0)
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch command {
	case "":
		err = sit(ctx)
	case "preview":
		err = preview(ctx)
	case "health":
		err = health()
	default:
		err = errors.New("usage: lamp-parliament [preview | health]")
	}
	if err != nil {
		log.Fatal(err)
	}
}

// sit runs one member. This is what a device does.
func sit(ctx context.Context) error {
	cfg, err := settings()
	if err != nil {
		return err
	}
	if os.Getenv("AMENDMENT") == "abolish-the-house" {
		// For showing what Admiral does with an update that cannot run.
		time.Sleep(2 * time.Second)
		return errors.New("the House may not abolish itself: this amendment is unconstitutional")
	}
	n, err := node.New(cfg, web.Handler())
	if err != nil {
		return err
	}
	go screen(ctx, n)
	log.Printf("Lamp Parliament %s: looking for %d members of %q on port %d", cfg.Version, cfg.Seats, cfg.House, cfg.Port)
	return n.Run(ctx)
}

func settings() (node.Config, error) {
	c := node.Config{House: env("HOUSE", "Lamp"), Dir: env("DATA", "/data"), Version: version}
	var errs []error
	number := func(name, fallback string) int {
		n, err := strconv.Atoi(env(name, fallback))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
		return n
	}
	c.Port = number("PORT", "8080")
	if c.Seats = number("SEATS", "3"); c.Seats != 3 && c.Seats != 5 {
		errs = append(errs, errors.New("SEATS must be 3 or 5, so that a majority exists"))
	}
	var err error
	if c.Debate, err = time.ParseDuration(env("DEBATE", "16s")); err != nil || c.Debate < time.Second {
		errs = append(errs, errors.New("DEBATE must be a length of time of at least a second, such as 16s"))
	}
	if c.Location, err = time.LoadLocation(env("TZ", "UTC")); err != nil {
		errs = append(errs, err)
	}
	return c, errors.Join(errs...)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func health() error {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + env("PORT", "8080") + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return nil
}
