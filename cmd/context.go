/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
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
		Run: func(cmd *cobra.Command, args []string) {
			ctxObj, err := context.New(cfgData.Konfigs, homedir)
			cobra.CheckErr(err)

			ctxObj.MskReqID = os.Getenv("MSK_REQID")
			if !noID && ctxObj.MskReqID == "" {
				log.Fatal().Msg(errNoReqID.Error())
			}

			contextListString, err := ctxObj.GetContextList()
			cobra.CheckErr(err)

			log.Debug().Msgf("%d context(s) found", len(contextListString))

			contextID := ""

			if len(args) == 1 {
				contextID = args[0]
			} else {
				switch len(contextListString) {
				case 0:
					log.Info().Msg("No context found")
					os.Exit(0)
				case 1:
					log.Info().Msg("Only one context found, using it")
					contextID = contextListString[0]
				default:
					var errContextID error

					contextID, errContextID = shell.LoadList("context", "", contextListString)
					cobra.CheckErr(errContextID)
				}
			}

			curKonfig, contextName, err := ctxObj.ResolveContext(contextID)
			cobra.CheckErr(err)
			log.Debug().Msgf("selected context: %s", contextName)
			log.Debug().Msgf("selected file: %s", curKonfig.FilePath)

			filePath, fileData, err := curKonfig.Generate(contextName, cfgContextsPath)
			cobra.CheckErr(err)

			err = konfig.SaveContextFile(filePath, fileData)
			cobra.CheckErr(err)

			log.Debug().Msg("KUBECONFIGTOUSE:" + filePath)

			if !noID {
				if err := writeCommandResult(ctxObj.MskReqID, filePath); err != nil {
					cobra.CheckErr(err)
				}
			} else {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "KUBECONFIGTOUSE:%s\n", filePath); err != nil {
					cobra.CheckErr(err)
				}
			}
		},
	}
)

func init() {
	rootCmd.AddCommand(contextCmd)
}
