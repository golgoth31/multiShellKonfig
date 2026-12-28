/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/golgoth31/multiShellKonfig/internal/context"
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/golgoth31/multiShellKonfig/pkg/shell"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

// contextCmd represents the context command
var (
	contextCmd = &cobra.Command{
		Use: "context",
		Aliases: []string{
			"ctx",
		},
		Short: "Set the KUBECONFIG env variable to a specific context",
		Args:  cobra.MaximumNArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			ctxObj, err := context.New(cfgData.Konfigs, homedir)
			if err != nil {
				return []string{}, cobra.ShellCompDirectiveError
			}

			contextListString, err := ctxObj.GetContextList()
			if err != nil {
				return []string{}, cobra.ShellCompDirectiveError
			}

			return contextListString, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: runContext,
	}
)

func runContext(cmd *cobra.Command, args []string) error {
	ctxObj, err := context.New(cfgData.Konfigs, homedir)
	if err != nil {
		return err
	}

	ctxObj.MskReqID = os.Getenv("MSK_REQID")
	if !noID && ctxObj.MskReqID == "" {
		return errNoReqID
	}

	contextListString, err := ctxObj.GetContextList()
	if err != nil {
		return err
	}
	log.Debug().Msgf("%d context(s) found", len(contextListString))
	if len(contextListString) == 0 {
		return errors.New("no context found")
	}

	contextID := ""
	if len(args) == 1 {
		contextID = args[0]
	} else if len(contextListString) == 1 {
		log.Info().Msg("Only one context found, using it")
		contextID = contextListString[0]
	} else {
		contextID, err = shell.LoadList("context", "", contextListString)
		if err != nil {
			return err
		}
	}

	curKonfig, contextName, err := ctxObj.ResolveContext(contextID)
	if err != nil {
		return err
	}
	log.Debug().Msgf("selected context: %s", contextName)
	log.Debug().Msgf("selected file: %s", curKonfig.FilePath)

	allowExec, err := cmd.Flags().GetBool("allow-exec")
	if err != nil {
		return err
	}
	filePath, fileData, err := curKonfig.GenerateWithOptions(contextName, cfgContextsPath, allowExec)
	if err != nil {
		return err
	}
	if err := konfig.SaveContextFile(filePath, fileData); err != nil {
		return err
	}

	log.Debug().Msg("KUBECONFIGTOUSE:" + filePath)
	if !noID {
		return writeCommandResult(ctxObj.MskReqID, filePath)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "KUBECONFIGTOUSE:%s\n", filePath)
	return err
}

func init() {
	contextCmd.Flags().Bool("allow-exec", false, "allow Kubernetes exec credential plugins")
	rootCmd.AddCommand(contextCmd)
}
