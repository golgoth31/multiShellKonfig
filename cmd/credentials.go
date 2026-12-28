package cmd

import (
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/spf13/cobra"
)

const (
	allowExecFlag          = "allow-exec"
	allowExternalFilesFlag = "allow-external-files"
)

func addCredentialFlags(cmd *cobra.Command, execUsage string) {
	cmd.Flags().Bool(allowExecFlag, false, execUsage)
	cmd.Flags().Bool(allowExternalFilesFlag, false, "read credential files located outside the kubeconfig directory")
}

func credentialPolicy(cmd *cobra.Command) (konfig.CredentialPolicy, error) {
	allowExec, err := cmd.Flags().GetBool(allowExecFlag)
	if err != nil {
		return konfig.CredentialPolicy{}, err
	}
	allowExternalFiles, err := cmd.Flags().GetBool(allowExternalFilesFlag)
	if err != nil {
		return konfig.CredentialPolicy{}, err
	}
	return konfig.CredentialPolicy{AllowExec: allowExec, AllowExternalFiles: allowExternalFiles}, nil
}
