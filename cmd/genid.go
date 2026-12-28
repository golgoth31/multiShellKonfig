/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// genidCmd represents the genid command
var genidCmd = &cobra.Command{
	Use:   "genid",
	Short: "Generate a uniq id used by the wrapper",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		filename, err := newRequestFile()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), filename)
		return err
	},
}

func init() {
	rootCmd.AddCommand(genidCmd)
}
