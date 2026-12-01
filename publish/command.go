package publish

import (
	"context"
	"os"
	"os/signal"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger/start"
)

var projectPath *string

// Register wires the `publish` command into start, as a leaf command.
func Register(projectFlag *string) {
	projectPath = projectFlag
	start.Add(&start.Command{
		Name:  "publish",
		Short: "Copy the rendered output to publishing destinations",
		Long: "Copy what the last renders wrote to the destinations named, as " +
			"folio.yml declares them under `publish`: a local folder, or a " +
			"folder on a host reached by ssh. Usage: folio publish <destination>...",
		Cmd: cmd,
	})
}

func cmd(c *start.Command) error {
	cfg, err := config.Load(*projectPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return Run(ctx, cfg, c.Args, Options{Log: os.Stderr})
}
