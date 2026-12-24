/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

// Package app holds the app command, which connects a folder on this computer
// to a project of Smarter App Builder.
package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/smarter-sh/smarter-cli/cmd"
	"github.com/spf13/cobra"
)

// longestAnswer is how late the platform may answer when there is nothing to
// do, with time to spare.
const longestAnswer = 40 * time.Second

var appCmd = &cobra.Command{
	Use:   "app",
	Short: "Work on an app of Smarter App Builder on this computer",
	Long: `Work on an app of Smarter App Builder on this computer.

App Builder is the assistant in the Smarter web console that designs an AI
application with you, and writes its manifests.`,
}

var connectCmd = &cobra.Command{
	Use:   "connect <folder> --project <id>",
	Short: "Connect a folder to an App Builder project",
	Long: `Connect a folder on this computer to an App Builder project:

smarter app connect <folder> --project <id>

Copy the command from the project's page: click Connect a folder. The folder
is created if there is none. It gets the project's files and a git repository,
and stays the same as the project for as long as this command runs. Press
Ctrl-C to disconnect it. Your files stay.

While the folder is connected, App Builder can change its files, and run
commands in it. The rules in the folder's .claude/settings.local.json, which
only you change, say which commands it may run without asking, and which it may
never run. It asks you in the chat about every other one. It never reaches
a file outside of the folder, git's own files, or its rules.`,
	Args: cobra.ExactArgs(1),
	Run: func(c *cobra.Command, args []string) {
		projectID, _ := c.Flags().GetString("project")
		isAgreed, _ := c.Flags().GetBool("yes")
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		// what it says is for a person, not data, so it goes to stderr.
		if err := connect(ctx, args[0], projectID, isAgreed, os.Stdin, os.Stderr); err != nil {
			cmd.ErrorOutput(err)
		}
	},
}

// connect connects a folder, and keeps it connected until the context ends.
func connect(ctx context.Context, name, projectID string, isAgreed bool, input io.Reader, output io.Writer) error {
	if strings.TrimSpace(projectID) == "" {
		return errors.New("--project is missing. Copy the whole command from the project's page in App Builder")
	}
	if cmd.RequestTimeout() < longestAnswer {
		return fmt.Errorf("the timeout is too short for this command. Use --timeout %s or more", longestAnswer)
	}
	opened, err := openFolder(name)
	if err != nil {
		return err
	}
	defer func() { _ = opened.root.Close() }()
	known, err := prepare(opened, projectID, isAgreed, input, output)
	if err != nil {
		return err
	}
	current := newSession(opened, projectID, output)
	answer, err := current.connect(known.FolderID)
	if err != nil {
		return err
	}
	if err := opened.prepareRepository(); err != nil {
		return err
	}
	if err := opened.writeMarker(known); err != nil {
		return err
	}
	current.say("Connecting %s to %s ...", opened.path, answer.ProjectName)
	if err := current.sync(ctx); err != nil {
		return err
	}
	current.say("Connected. Go on in App Builder. Press Ctrl-C here to disconnect.")
	if err := current.run(ctx, known.FolderID); err != nil {
		return err
	}
	current.say("Disconnected. Your files stay in %s", opened.path)
	return nil
}

// prepare returns the folder's id, and a new one for a folder that was never
// connected. The person is asked first if a new folder has files already.
func prepare(opened *folder, projectID string, isAgreed bool, input io.Reader, output io.Writer) (marker, error) {
	known, isKnown, err := opened.readMarker()
	if err != nil {
		return known, err
	}
	if isKnown {
		if known.ProjectID != projectID {
			return known, fmt.Errorf("%s belongs to another App Builder project. Choose another folder for this one", opened.path)
		}
		return known, nil
	}
	isEmpty, err := opened.isEmpty()
	if err != nil {
		return known, err
	}
	if !isEmpty && !isAgreed {
		_, _ = fmt.Fprintf(output, "%s has files already. App Builder will read them, and add the project's files to them.\nNone of yours is replaced. Go on? [y/N] ", opened.path)
		reply, _ := bufio.NewReader(input).ReadString('\n')
		if reply = strings.ToLower(strings.TrimSpace(reply)); reply != "y" && reply != "yes" {
			return known, errors.New("nothing was changed")
		}
	}
	return marker{FolderID: newID(), ProjectID: projectID}, nil
}

func init() {
	cmd.RootCmd.AddCommand(appCmd)
	appCmd.AddCommand(connectCmd)
	connectCmd.Flags().String("project", "", "the project's id, which its page shows")
	connectCmd.Flags().BoolP("yes", "y", false, "connect a folder that has files already without asking")
}
