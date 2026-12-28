/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

const wrapperTemplate = `
msk() {
  export MSK_REQID="$(msk-bin genid)"
  res=$(msk-bin "$@")
  msk_status=$?
  if [[ -n "${MSK_REQID:-}" && -f "${MSK_REQID}" ]]; then
    file_res=$(cat "${MSK_REQID}")
    if [[ -n "${file_res}" ]]; then
      res="${file_res}"
    fi
  fi
  if [[ "${res}" == KUBECONFIGTOUSE:* ]]; then
    export KUBECONFIG="${res#KUBECONFIGTOUSE:}"
  elif [[ -n "${res}" ]]; then
    printf '%s\n' "${res}"
  fi
  if [[ -n "${MSK_REQID:-}" ]]; then
    rm -f "${MSK_REQID}"
    rmdir "${MSK_REQID%/*}"
  fi
  unset MSK_REQID
  return "${msk_status}"
}
`

// shellWrapper returns the wrapper for a supported shell.
func shellWrapper(shellName string) (string, error) {
	switch shellName {
	case "bash", "zsh":
		return wrapperTemplate, nil
	default:
		return "", fmt.Errorf("multiShellKonfig currently does not support %s", shellName)
	}
}

// shellwrapperCmd represents the shellwrapper command
var shellwrapperCmd = &cobra.Command{
	Use:   "shellwrapper",
	Short: "Wrap a shell function around msk-bin",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		wrapper, err := shellWrapper(args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), wrapper)
		return err
	},
}

func init() {
	rootCmd.AddCommand(shellwrapperCmd)
}
