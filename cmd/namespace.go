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
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/golgoth31/multiShellKonfig/pkg/shell"
	"github.com/rs/zerolog/log"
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
	// From here on, errors are not about command usage.
	cmd.SilenceUsage = true

	nsObj, err := namespace.New(os.Getenv("KUBECONFIG"))
	if err != nil {
		return err
	}
	policy, err := credentialPolicy(cmd)
	if err != nil {
		return err
	}
	nsObj.MskReqID = os.Getenv("MSK_REQID")
	if !noID && nsObj.MskReqID == "" {
		return errNoReqID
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
	if err := konfig.ValidateNamespace(localNamespace); err != nil {
		return err
	}

	kubeConfigPath, err := konfig.ResolvePath(nsObj.CurKubeConfig, homedir)
	if err != nil {
		return err
	}
	kubeConfig, err := konfig.Load(kubeConfigPath, homedir)
	if err != nil {
		return err
	}
	current, err := konfig.CurrentContext(kubeConfig)
	if err != nil {
		return err
	}
	current.Context.Namespace = localNamespace

	// The new file is written next to the current one, so relative paths used
	// by other contexts stay valid.
	baseDir := filepath.Dir(kubeConfigPath)
	if err := konfig.InlineCurrentCredentials(kubeConfig, baseDir, policy); err != nil {
		return err
	}
	fileData, err := json.Marshal(kubeConfig)
	if err != nil {
		return err
	}
	filePath := filepath.Join(baseDir, localNamespace+".yaml")
	if err := konfig.SaveContextFile(baseDir, filePath, fileData); err != nil {
		return err
	}

	log.Debug().Msg("KUBECONFIGTOUSE:" + filePath)
	if !noID {
		return writeCommandResult(nsObj.MskReqID, filePath)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "KUBECONFIGTOUSE:%s\n", filePath)
	return err
}

func init() {
	addCredentialFlags(namespaceCmd, "allow the exec credential plugin to run when listing namespaces")
	rootCmd.AddCommand(namespaceCmd)
}
