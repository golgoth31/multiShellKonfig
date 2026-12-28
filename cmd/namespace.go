/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"os"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/namespace"
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/golgoth31/multiShellKonfig/pkg/shell"
	"github.com/spf13/cobra"
)

// namespaceCmd represents the namespace command
var (
	namespaceCmd = &cobra.Command{
		Use: "namespace",
		Aliases: []string{
			"ns",
		},
		Short: "Set the KUBECONFIG env variable to a specific namespace in the current context",
		Args:  cobra.MaximumNArgs(1),
		// Completion must stay offline and never run a credential plugin, so it
		// only suggests the current namespace.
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
		RunE: runNamespace,
	}
)

func runNamespace(cmd *cobra.Command, args []string) error {
	nsObj, err := namespace.New(os.Getenv("KUBECONFIG"))
	if err != nil {
		return err
	}
	policy, err := credentialPolicy(cmd)
	if err != nil {
		return err
	}
	reqID, err := requestID()
	if err != nil {
		return err
	}

	localNamespace := ""
	if len(args) == 1 {
		localNamespace = args[0]
	} else {
		currentNs, namespaceList, err := nsObj.GetNsList(cmd.Context(), policy)
		if err != nil {
			return err
		}
		localNamespace, err = shell.LoadList("namespace", currentNs, namespaceList)
		if err != nil {
			return err
		}
	}

	filePath, err := konfig.SwitchNamespace(nsObj.CurKubeConfig, homedir, localNamespace, policy)
	if err != nil {
		return err
	}
	return emitKubeconfig(cmd, reqID, filePath)
}

func init() {
	addCredentialFlags(namespaceCmd, "allow the exec credential plugin to run when listing namespaces")
	rootCmd.AddCommand(namespaceCmd)
}
