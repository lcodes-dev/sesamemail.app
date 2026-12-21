package commands

import (
	"context"
	"flag"
	"fmt"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/actions"
	"app/onboarding"
)

// Start runs a self-hosted Sesame in one process: it migrates, points AWS at this APP_URL when it changed, says where
// to create the first account on a fresh install, then serves the app while it works the queue and runs the schedule.
type Start struct {
	// App runs the commands Start is made of; bootstrap sets it when the application is built.
	App *laravel.App

	workers int
}

func (*Start) Name() string { return "start" }
func (*Start) Description() string {
	return "Migrate, then serve Sesame with its queue worker and scheduler in one process, for self-hosting"
}

func (s *Start) Flags(flags *flag.FlagSet) {
	flags.IntVar(&s.workers, "workers", 4, "The `count` of queued jobs to run at the same time")
}

func (*Start) LongRunning() bool { return true }

func (s *Start) Run(ctx context.Context, c *console.Console) error {
	if config.From(ctx).App.Cloud {
		c.Error("Laravel Cloud runs Sesame's web, queue and scheduler processes itself: deploy with `migrate --force`, not `start`.")
		return console.Exit(1)
	}

	if err := s.App.Call(ctx, c, "migrate", "--force"); err != nil {
		return err
	}
	if err := s.App.Call(ctx, c, "aws:sync-webhooks", "--if-changed"); err != nil {
		c.Warnf("Couldn't point AWS's webhooks at this server yet: %v", err)
	}
	if err := onboarding.PublishTemplate(ctx); err != nil {
		c.Warnf("Couldn't publish the AWS connection template yet: %v", err)
	}
	pending, err := actions.SetupPending(ctx)
	if err != nil {
		return err
	}
	if pending {
		c.Success("Sesame is ready. Open " + config.From(ctx).App.URL + " to create your account.")
	}

	return s.serve(ctx, c)
}

// serve runs the web server, the queue worker and the scheduler until one of them stops, then stops the others.
func (s *Start) serve(ctx context.Context, c *console.Console) error {
	running, stop := context.WithCancel(ctx)
	defer stop()

	commands := [][]string{
		{"serve"},
		{"queue:work", "--concurrency", strconv.Itoa(max(s.workers, 1))},
		{"schedule:work"},
	}
	type stopped struct {
		name string
		err  error
	}
	done := make(chan stopped, len(commands))
	for _, args := range commands {
		go func() {
			done <- stopped{args[0], s.App.Call(running, console.New(nil, c.Stdout(), c.Stderr()), args...)}
		}()
	}

	first := <-done
	stop()
	for range len(commands) - 1 {
		<-done
	}

	switch {
	case ctx.Err() != nil:
		return nil
	case first.err != nil:
		return fmt.Errorf("%s: %w", first.name, first.err)
	default:
		return fmt.Errorf("%s stopped on its own", first.name)
	}
}
