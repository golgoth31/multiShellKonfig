/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"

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

	reqID, err := requestID()
	if err != nil {
		return err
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

	policy, err := credentialPolicy(cmd)
	if err != nil {
		return err
	}
	filePath, fileData, err := curKonfig.Generate(contextName, cfgContextsPath, policy)
	if err != nil {
		return err
	}
	if err := konfig.SaveContextFile(cfgContextsPath, filePath, fileData); err != nil {
		return err
	}

	return emitKubeconfig(cmd, reqID, filePath)
}

func init() {
	addCredentialFlags(contextCmd, "keep exec credential plugins in the generated kubeconfig (kubectl will run them)")
	rootCmd.AddCommand(contextCmd)
}
