/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/namespace"
	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/golgoth31/multiShellKonfig/pkg/shell"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

// namespaceCmd represents the context command
var (
	namespaceCmd = &cobra.Command{
		Use: "namespace",
		Aliases: []string{
			"ns",
		},
		Short: "Set the KUBECONFIG env variable to a specific namespace in the current context",
		Args:  cobra.MaximumNArgs(1),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			nsObj, err := namespace.New(os.Getenv("KUBECONFIG"))
			if err != nil {
				return []string{}, cobra.ShellCompDirectiveError
			}
			currentNs, err := nsObj.CurrentNamespace()
			if err != nil {
				return []string{}, cobra.ShellCompDirectiveError
			}
			if currentNs == "" || !strings.HasPrefix(currentNs, toComplete) {
				return []string{}, cobra.ShellCompDirectiveNoFileComp
			}
			return []string{currentNs}, cobra.ShellCompDirectiveNoFileComp
		},
		Run: func(cmd *cobra.Command, args []string) {
			nsObj, err := namespace.New(os.Getenv("KUBECONFIG"))
			cobra.CheckErr(err)
			allowExec, err := cmd.Flags().GetBool("allow-exec")
			cobra.CheckErr(err)

			nsObj.MskReqID = os.Getenv("MSK_REQID")
			if !noID && nsObj.MskReqID == "" {
				log.Fatal().Msg(errNoReqID.Error())
			}

			localNamespace := ""
			if len(args) == 1 {
				localNamespace = args[0]
			} else {
				currentNs, namespaceList, err := nsObj.GetNsList(cmd.Context(), allowExec)
				cobra.CheckErr(err)

				ns, err := shell.LoadList("namespace", currentNs, namespaceList)
				cobra.CheckErr(err)
				localNamespace = ns
			}
			if err := konfig.ValidateNamespace(localNamespace); err != nil {
				cobra.CheckErr(err)
			}

			kubeConfig, err := konfig.Load(nsObj.CurKubeConfig, homedir)
			cobra.CheckErr(err)
			currentContextIndex := -1
			for index := range kubeConfig.Contexts {
				if kubeConfig.Contexts[index].Name == kubeConfig.CurrentContext {
					currentContextIndex = index
					break
				}
			}
			if currentContextIndex < 0 {
				cobra.CheckErr(fmt.Errorf("current context %q not found", kubeConfig.CurrentContext))
			}
			kubeConfig.Contexts[currentContextIndex].Context.Namespace = localNamespace

			kubeConfigPath := nsObj.CurKubeConfig
			if strings.HasPrefix(kubeConfigPath, "~/") {
				kubeConfigPath = filepath.Join(homedir, kubeConfigPath[2:])
			}
			if err := konfig.SanitizeV1Config(kubeConfig, filepath.Dir(kubeConfigPath), allowExec); err != nil {
				cobra.CheckErr(err)
			}
			filePath, err := securefs.SecureJoin(filepath.Dir(kubeConfigPath), localNamespace+".yaml")
			cobra.CheckErr(err)

			fileData, err := json.Marshal(kubeConfig)
			cobra.CheckErr(err)
			if err := konfig.SaveContextFile(filePath, fileData); err != nil {
				cobra.CheckErr(err)
			}

			log.Debug().Msg("KUBECONFIGTOUSE:" + filePath)
			if !noID {
				if err := writeCommandResult(nsObj.MskReqID, filePath); err != nil {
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
	namespaceCmd.Flags().Bool("allow-exec", false, "allow Kubernetes exec credential plugins")
	rootCmd.AddCommand(namespaceCmd)
}
